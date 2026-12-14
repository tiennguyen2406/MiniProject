//go:build integration

package grpc_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	stockv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/stock/v1"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	stockgrpc "github.com/tiennguyen2406/MiniProject/services/stock/internal/adapter/grpc"
	"github.com/tiennguyen2406/MiniProject/services/stock/internal/usecase"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

const (
	tenantAID = "11111111-1111-1111-1111-111111111111"
	tenantBID = "22222222-2222-2222-2222-222222222222"
)

func TestStockRLS_AC04_CrossTenantIsolation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	appPool := setupIsolatedTestDB(t, ctx)
	client := startTestStockServer(t, appPool)

	dungCtx := tenant.AppendToOutgoingContext(ctx, tenant.NewIdentity(
		uuid.MustParse(tenantBID),
		"dung",
		[]string{"order.create", "order.approve"},
	))

	// 1. gRPC ListItems as Tenant B must return only Tenant B's 2 items.
	listResp, err := client.ListItems(dungCtx, &stockv1.ListItemsRequest{})
	if err != nil {
		t.Fatalf("ListItems failed: %v", err)
	}
	if len(listResp.GetItems()) != 2 {
		t.Fatalf("got %d items for Tenant B, want 2", len(listResp.GetItems()))
	}
	for _, it := range listResp.GetItems() {
		if it.GetSku() == "BAN-01" || it.GetSku() == "GHE-01" || it.GetSku() == "DEN-01" {
			t.Fatalf("Tenant B saw Tenant A item %s", it.GetSku())
		}
	}

	// 2. gRPC GetItems asking for Tenant A's SKU must return NOT_FOUND.
	_, err = client.GetItems(dungCtx, &stockv1.GetItemsRequest{Skus: []string{"BAN-01"}})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("got code %v, want NOT_FOUND", status.Code(err))
	}

	// 3. Direct SQL query as mini_app with Tenant B set must also return 0 rows for Tenant A SKU.
	conn, err := appPool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire conn: %v", err)
	}
	defer conn.Release()

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantBID); err != nil {
		t.Fatalf("set_config: %v", err)
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM mini_stock.stock_items WHERE sku = 'BAN-01'").Scan(&count); err != nil {
		t.Fatalf("query stock_items: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 rows for Tenant A SKU under Tenant B RLS, got %d", count)
	}
}

func TestRLS_AC12_MissingTenantAndDeleteDenied(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	appPool := setupIsolatedTestDB(t, ctx)

	// 1. Query business tables as mini_app without setting app.tenant_id -> must fail.
	for _, tbl := range []string{"mini_stock.stock_items", "mini_order.orders"} {
		var cnt int
		err := appPool.QueryRow(ctx, "SELECT count(*) FROM "+tbl).Scan(&cnt)
		if err == nil {
			t.Fatalf("expected error querying %s without app.tenant_id, got count=%d", tbl, cnt)
		}
	}

	// 2. DELETE as mini_app (even with app.tenant_id set) -> permission denied (SQLSTATE 42501).
	conn, err := appPool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire conn: %v", err)
	}
	defer conn.Release()

	for _, tbl := range []string{"mini_stock.stock_items", "mini_order.orders"} {
		tx, err := conn.Begin(ctx)
		if err != nil {
			t.Fatalf("begin tx: %v", err)
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantAID); err != nil {
			t.Fatalf("set_config: %v", err)
		}
		_, delErr := tx.Exec(ctx, "DELETE FROM "+tbl)
		_ = tx.Rollback(ctx)

		var pgErr *pgconn.PgError
		if !errors.As(delErr, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("expected permission denied (42501) on DELETE %s, got %v", tbl, delErr)
		}
	}
}

func TestStockAdjust_EX03_SafeAdjustmentAndBelowReservedDenied(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	appPool := setupIsolatedTestDB(t, ctx)
	client := startTestStockServer(t, appPool)

	anCtx := tenant.AppendToOutgoingContext(ctx, tenant.NewIdentity(uuid.MustParse(tenantAID), "an", []string{"order.create"}))
	if _, err := client.AdjustStock(anCtx, &stockv1.AdjustStockRequest{Sku: "BAN-01", Delta: 5}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("expected PERMISSION_DENIED without stock.adjust, got %v", err)
	}

	holdStockForAdjustTest(t, ctx, appPool, "BAN-01", 2)

	chiCtx := tenant.AppendToOutgoingContext(ctx, tenant.NewIdentity(uuid.MustParse(tenantAID), "chi", []string{"order.approve", "stock.adjust"}))
	_, err := client.AdjustStock(chiCtx, &stockv1.AdjustStockRequest{Sku: "BAN-01", Delta: -9})
	assertFailedPreconditionReason(t, err, "ON_HAND_BELOW_RESERVED")

	got, err := client.GetItems(chiCtx, &stockv1.GetItemsRequest{Skus: []string{"BAN-01"}})
	if err != nil || len(got.GetItems()) != 1 || got.GetItems()[0].GetOnHand() != 10 || got.GetItems()[0].GetReserved() != 2 {
		t.Fatalf("expected BAN-01 unchanged (10/2) after rejected adjust, got %+v err=%v", got.GetItems(), err)
	}

	edgeResp, err := client.AdjustStock(chiCtx, &stockv1.AdjustStockRequest{Sku: "BAN-01", Delta: -8})
	if err != nil || edgeResp.GetItem().GetOnHand() != 2 || edgeResp.GetItem().GetAvailable() != 0 {
		t.Fatalf("expected boundary adjust on_hand=2 available=0, got %+v err=%v", edgeResp.GetItem(), err)
	}

	incResp, err := client.AdjustStock(chiCtx, &stockv1.AdjustStockRequest{Sku: "BAN-01", Delta: 5})
	if err != nil || incResp.GetItem().GetOnHand() != 7 || incResp.GetItem().GetAvailable() != 5 {
		t.Fatalf("expected +5 adjust on_hand=7 available=5, got %+v err=%v", incResp.GetItem(), err)
	}

	dungCtx := tenant.AppendToOutgoingContext(ctx, tenant.NewIdentity(uuid.MustParse(tenantBID), "dung", []string{"order.create", "order.approve", "stock.adjust"}))
	if _, err := client.AdjustStock(dungCtx, &stockv1.AdjustStockRequest{Sku: "BAN-01", Delta: 1}); status.Code(err) != codes.NotFound {
		t.Fatalf("expected NOT_FOUND on cross-tenant adjust, got %v", err)
	}
}

func holdStockForAdjustTest(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sku string, qty int32) {
	t.Helper()
	orderID := uuid.New()
	env, _, err := outbox.NewEnvelope(outbox.EnvelopeInput{
		EventType:     outbox.EventOrderApproved,
		Source:        "order",
		TenantID:      uuid.MustParse(tenantAID),
		CorrelationID: orderID.String(),
		Data: outbox.OrderApprovedData{
			OrderID: orderID.String(),
			Lines:   []outbox.OrderLineItem{{SKU: sku, Quantity: qty}},
		},
	})
	if err != nil {
		t.Fatalf("build envelope: %v", err)
	}
	if err := usecase.NewStockUsecase(pool).ReserveForOrder(ctx, "stock-reserve", env); err != nil {
		t.Fatalf("ReserveForOrder failed: %v", err)
	}
}

func assertFailedPreconditionReason(t *testing.T, err error, wantReason string) {
	t.Helper()
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("got code %v, want FAILED_PRECONDITION (err=%v)", status.Code(err), err)
	}
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetReason() == wantReason {
			return
		}
	}
	t.Fatalf("expected ErrorInfo reason %q, got err %v", wantReason, err)
}

func startTestStockServer(t *testing.T, pool *pgxpool.Pool) stockv1.StockServiceClient {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := grpc.NewServer(grpc.UnaryInterceptor(tenant.UnaryServerInterceptor()))
	stockv1.RegisterStockServiceServer(srv, stockgrpc.NewServer(usecase.NewStockUsecase(pool)))

	go func() {
		_ = srv.Serve(lis)
	}()
	t.Cleanup(func() {
		srv.Stop()
	})

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial grpc: %v", err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
	})
	return stockv1.NewStockServiceClient(conn)
}

func setupIsolatedTestDB(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	beRoot := findBERoot(t)
	loadDotEnv(filepath.Join(beRoot, ".env"))

	host := envOr("POSTGRES_HOST", "127.0.0.1")
	port := envOr("POSTGRES_PORT", "5432")
	pgUser := envOr("POSTGRES_USER", "postgres")
	pgPass := os.Getenv("POSTGRES_PASSWORD")
	adminDB := envOr("POSTGRES_DB", "neo_mini")
	appUser := envOr("MINI_APP_USER", "mini_app")
	appPass := os.Getenv("MINI_APP_PASSWORD")
	if pgPass == "" || appPass == "" {
		t.Fatal("POSTGRES_PASSWORD and MINI_APP_PASSWORD must be set (in env or be/.env)")
	}

	adminDSN := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", pgUser, pgPass, host, port, adminDB)
	adminPool, err := db.NewPool(ctx, adminDSN)
	if err != nil {
		t.Fatalf("connect admin postgres: %v", err)
	}

	testDB := "neo_mini_test_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+testDB+" TEMPLATE template0"); err != nil {
		adminPool.Close()
		t.Fatalf("create test db %s: %v", testDB, err)
	}

	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = adminPool.Exec(cleanCtx, "DROP DATABASE IF EXISTS "+testDB+" WITH (FORCE)")
		adminPool.Close()
	})

	testAdminDSN := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", pgUser, pgPass, host, port, testDB)
	testAdminPool, err := db.NewPool(ctx, testAdminDSN)
	if err != nil {
		t.Fatalf("connect test admin db: %v", err)
	}
	defer testAdminPool.Close()

	migrations := []string{
		filepath.Join(beRoot, "services", "stock", "migrations", "00001_init_stock.sql"),
		filepath.Join(beRoot, "services", "stock", "migrations", "00002_seed_stock.sql"),
		filepath.Join(beRoot, "services", "stock", "migrations", "00003_add_released_reservation_status.sql"),
		filepath.Join(beRoot, "services", "stock", "migrations", "00004_add_dead_letter.sql"),
		filepath.Join(beRoot, "services", "order", "migrations", "00001_init_order.sql"),
		filepath.Join(beRoot, "services", "order", "migrations", "00002_add_cancelled_status.sql"),
		filepath.Join(beRoot, "services", "order", "migrations", "00003_add_dead_letter.sql"),
		filepath.Join(beRoot, "services", "order", "migrations", "00004_add_audit_logs.sql"),
	}
	for _, m := range migrations {
		upSQL := extractGooseUp(t, m)
		if _, err := testAdminPool.Exec(ctx, upSQL); err != nil {
			t.Fatalf("apply migration %s: %v", m, err)
		}
	}

	appDSN := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", appUser, appPass, host, port, testDB)
	appPool, err := db.NewPool(ctx, appDSN)
	if err != nil {
		t.Fatalf("connect mini_app to test db: %v", err)
	}
	t.Cleanup(func() {
		appPool.Close()
	})
	return appPool
}

func extractGooseUp(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read migration %s: %v", path, err)
	}
	content := string(raw)
	upIdx := strings.Index(content, "-- +goose Up")
	downIdx := strings.Index(content, "-- +goose Down")
	if upIdx == -1 {
		t.Fatalf("missing '-- +goose Up' in %s", path)
	}
	start := upIdx + len("-- +goose Up")
	if downIdx == -1 || downIdx < start {
		return content[start:]
	}
	return content[start:downIdx]
}

func findBERoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate be/go.mod")
		}
		dir = parent
	}
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, strings.TrimSpace(v))
		}
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
