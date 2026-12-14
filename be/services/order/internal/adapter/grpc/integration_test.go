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
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	orderv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/order/v1"
	stockv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/stock/v1"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	ordergrpc "github.com/tiennguyen2406/MiniProject/services/order/internal/adapter/grpc"
	orderrepo "github.com/tiennguyen2406/MiniProject/services/order/internal/adapter/repo"
	orderuc "github.com/tiennguyen2406/MiniProject/services/order/internal/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	tenantAID = "11111111-1111-1111-1111-111111111111"
	tenantBID = "22222222-2222-2222-2222-222222222222"
)

func TestOrderRLS_AC04_CrossTenantGetOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	appPool := setupIsolatedTestDB(t, ctx)
	orderClient := startTestServers(t, appPool)

	anCtx := withUserAndKey(ctx, tenantAID, "an", []string{"order.create"}, uuid.NewString())
	created, err := orderClient.CreateOrder(anCtx, &orderv1.CreateOrderRequest{
		Lines: []*orderv1.CreateOrderLineInput{
			{Sku: "BAN-01", Quantity: 1},
		},
	})
	if err != nil {
		t.Fatalf("an CreateOrder failed: %v", err)
	}
	orderID := created.GetOrder().GetId()

	// 1. dung (Tenant B) calling GetOrder with Tenant A's exact order ID -> NOT_FOUND.
	dungCtx := withUserAndKey(ctx, tenantBID, "dung", []string{"order.create", "order.approve"}, "")
	_, err = orderClient.GetOrder(dungCtx, &orderv1.GetOrderRequest{Id: orderID})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("got code %v, want NOT_FOUND", status.Code(err))
	}

	// 2. Direct SQL query as mini_app with Tenant B set -> 0 rows.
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
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM mini_order.orders WHERE id = $1", orderID).Scan(&count); err != nil {
		t.Fatalf("query orders: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 rows for Tenant A order under Tenant B RLS, got %d", count)
	}
}

func TestCreateOrder_AC10_IdempotencyConcurrent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	appPool := setupIsolatedTestDB(t, ctx)
	orderClient := startTestServers(t, appPool)

	idemKey := uuid.NewString()
	req := &orderv1.CreateOrderRequest{
		Lines: []*orderv1.CreateOrderLineInput{
			{Sku: "BAN-01", Quantity: 2},
			{Sku: "DEN-01", Quantity: 1},
		},
	}

	// Fire 2 concurrent CreateOrder calls with the exact same Idempotency-Key.
	startCh := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]*orderv1.Order, 2)
	errs := make([]error, 2)

	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startCh
			callCtx := withUserAndKey(ctx, tenantAID, "an", []string{"order.create"}, idemKey)
			resp, err := orderClient.CreateOrder(callCtx, req)
			errs[idx] = err
			if resp != nil {
				results[idx] = resp.GetOrder()
			}
		}(i)
	}
	close(startCh)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent call %d failed: %v", i, err)
		}
	}
	if results[0].GetId() != results[1].GetId() || results[0].GetCode() != "DH-000001" || results[1].GetCode() != "DH-000001" {
		t.Fatalf("expected identical DH-000001 order, got (%s, %s) and (%s, %s)",
			results[0].GetId(), results[0].GetCode(), results[1].GetId(), results[1].GetCode())
	}

	// Next distinct order must get DH-000002 (order_counters did not skip a number).
	secondCtx := withUserAndKey(ctx, tenantAID, "an", []string{"order.create"}, uuid.NewString())
	second, err := orderClient.CreateOrder(secondCtx, req)
	if err != nil {
		t.Fatalf("second CreateOrder failed: %v", err)
	}
	if second.GetOrder().GetCode() != "DH-000002" {
		t.Fatalf("got code %s, want DH-000002 (counter must not skip)", second.GetOrder().GetCode())
	}
}

func TestOrderAudit_EX06_ApproveRejectLoggedAndAppendOnly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	appPool := setupIsolatedTestDB(t, ctx)
	orderClient := startTestServers(t, appPool)

	anCtx := withUserAndKey(ctx, tenantAID, "an", []string{"order.create"}, uuid.NewString())
	ord1, err := orderClient.CreateOrder(anCtx, &orderv1.CreateOrderRequest{
		Lines: []*orderv1.CreateOrderLineInput{{Sku: "BAN-01", Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("CreateOrder 1 failed: %v", err)
	}
	anCtx2 := withUserAndKey(ctx, tenantAID, "an", []string{"order.create"}, uuid.NewString())
	ord2, err := orderClient.CreateOrder(anCtx2, &orderv1.CreateOrderRequest{
		Lines: []*orderv1.CreateOrderLineInput{{Sku: "BAN-01", Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("CreateOrder 2 failed: %v", err)
	}

	chiCtx := withUserAndKey(ctx, tenantAID, "chi", []string{"order.approve"}, "")
	if _, err := orderClient.ApproveOrder(chiCtx, &orderv1.ApproveOrderRequest{Id: ord1.GetOrder().GetId()}); err != nil {
		t.Fatalf("ApproveOrder failed: %v", err)
	}
	wantReason := "Thiếu chứng từ giao nhận kho"
	if _, err := orderClient.RejectOrder(chiCtx, &orderv1.RejectOrderRequest{
		Id:     ord2.GetOrder().GetId(),
		Reason: wantReason,
	}); err != nil {
		t.Fatalf("RejectOrder failed: %v", err)
	}

	assertAuditRow(t, ctx, appPool, ord1.GetOrder().GetId(), "APPROVE", "APPROVED", "")
	assertAuditRow(t, ctx, appPool, ord2.GetOrder().GetId(), "REJECT", "REJECTED", wantReason)
	assertAuditAppendOnlyAndRLS(t, ctx, appPool)
}

func assertAuditRow(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	orderID, action, toStatus, wantReason string,
) {
	t.Helper()
	tCtx := tenant.WithIdentity(ctx, tenant.NewIdentity(uuid.MustParse(tenantAID), "chi", nil))
	var actor, gotAction, fromSt, toSt, reason string
	var createdAt time.Time
	err := db.InTx(tCtx, pool, func(tx pgx.Tx) error {
		return tx.QueryRow(
			tCtx,
			`SELECT actor, action, from_status, to_status, COALESCE(reason, ''), created_at
			 FROM mini_order.audit_logs WHERE order_id = $1`,
			uuid.MustParse(orderID),
		).Scan(&actor, &gotAction, &fromSt, &toSt, &reason, &createdAt)
	})
	if err != nil {
		t.Fatalf("query audit_logs for %s: %v", orderID, err)
	}
	if actor != "chi" || gotAction != action || fromSt != "PENDING_APPROVAL" || toSt != toStatus || reason != wantReason || createdAt.IsZero() {
		t.Fatalf("unexpected audit row: actor=%s action=%s %s->%s reason=%q at=%v", actor, gotAction, fromSt, toSt, reason, createdAt)
	}
}

func assertAuditAppendOnlyAndRLS(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	tACtx := tenant.WithIdentity(ctx, tenant.NewIdentity(uuid.MustParse(tenantAID), "chi", nil))
	for _, stmt := range []string{
		`UPDATE mini_order.audit_logs SET actor = 'tamper'`,
		`DELETE FROM mini_order.audit_logs`,
	} {
		err := db.InTx(tACtx, pool, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(tACtx, stmt)
			return execErr
		})
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("expected SQLSTATE 42501 for %q, got %v", stmt, err)
		}
	}

	tBCtx := tenant.WithIdentity(ctx, tenant.NewIdentity(uuid.MustParse(tenantBID), "dung", nil))
	var cnt int
	if err := db.InTx(tBCtx, pool, func(tx pgx.Tx) error {
		return tx.QueryRow(tBCtx, `SELECT count(*) FROM mini_order.audit_logs`).Scan(&cnt)
	}); err != nil {
		t.Fatalf("query audit_logs as Tenant B: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("expected 0 audit rows visible to Tenant B via RLS, got %d", cnt)
	}
}

func withUserAndKey(ctx context.Context, tenantID, userID string, caps []string, idemKey string) context.Context {
	out := tenant.AppendToOutgoingContext(ctx, tenant.NewIdentity(uuid.MustParse(tenantID), userID, caps))
	if idemKey != "" {
		out = metadata.AppendToOutgoingContext(out, "x-idempotency-key", idemKey)
	}
	return out
}

type testStockServer struct {
	stockv1.UnimplementedStockServiceServer
	pool *pgxpool.Pool
}

func (s *testStockServer) GetItems(ctx context.Context, req *stockv1.GetItemsRequest) (*stockv1.GetItemsResponse, error) {
	var items []*stockv1.StockItem
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT sku, name, unit_price, currency_code, on_hand, reserved
			 FROM mini_stock.stock_items WHERE sku = ANY($1::text[]) ORDER BY sku`,
			req.GetSkus(),
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var sku, name, curr string
			var price decimal.Decimal
			var onHand, reserved int32
			if err := rows.Scan(&sku, &name, &price, &curr, &onHand, &reserved); err != nil {
				return err
			}
			items = append(items, &stockv1.StockItem{
				Sku:       sku,
				Name:      name,
				UnitPrice: &stockv1.Money{Amount: price.StringFixed(2), CurrencyCode: strings.TrimSpace(curr)},
				OnHand:    onHand,
				Reserved:  reserved,
				Available: onHand - reserved,
			})
		}
		return rows.Err()
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if len(items) != len(req.GetSkus()) {
		return nil, status.Error(codes.NotFound, "missing sku")
	}
	return &stockv1.GetItemsResponse{Items: items}, nil
}

func startTestServers(t *testing.T, pool *pgxpool.Pool) orderv1.OrderServiceClient {
	t.Helper()

	stockLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen stock: %v", err)
	}
	stockSrv := grpc.NewServer(grpc.UnaryInterceptor(tenant.UnaryServerInterceptor()))
	stockv1.RegisterStockServiceServer(stockSrv, &testStockServer{pool: pool})
	go func() { _ = stockSrv.Serve(stockLis) }()
	t.Cleanup(func() { stockSrv.Stop() })

	stockConn, err := grpc.NewClient(stockLis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial stock: %v", err)
	}
	t.Cleanup(func() { _ = stockConn.Close() })

	orderLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen order: %v", err)
	}
	orderSrv := grpc.NewServer(grpc.UnaryInterceptor(tenant.UnaryServerInterceptor()))
	uc := orderuc.NewOrderUsecase(orderrepo.NewPgTxManager(pool), ordergrpc.NewGRPCStockClient(stockv1.NewStockServiceClient(stockConn)))
	orderv1.RegisterOrderServiceServer(orderSrv, ordergrpc.NewServer(uc))
	go func() { _ = orderSrv.Serve(orderLis) }()
	t.Cleanup(func() { orderSrv.Stop() })

	orderConn, err := grpc.NewClient(orderLis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial order: %v", err)
	}
	t.Cleanup(func() { _ = orderConn.Close() })
	return orderv1.NewOrderServiceClient(orderConn)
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
