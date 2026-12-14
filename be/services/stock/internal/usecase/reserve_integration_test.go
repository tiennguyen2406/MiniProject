//go:build integration

package usecase_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	"github.com/tiennguyen2406/MiniProject/services/stock/internal/usecase"
)

var tenantAUUID = uuid.MustParse("11111111-1111-1111-1111-111111111111")

func TestReserve_AC07_DuplicateOrderApprovedEvent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	appPool, _ := setupStockTestDB(t, ctx)
	uc := usecase.NewStockUsecase(appPool)

	orderID := uuid.NewString()
	env, _, err := outbox.NewEnvelope(outbox.EnvelopeInput{
		EventType:     outbox.EventOrderApproved,
		Source:        "order",
		TenantID:      tenantAUUID,
		CorrelationID: orderID,
		Data: outbox.OrderApprovedData{
			OrderID: orderID,
			Lines:   []outbox.OrderLineItem{{SKU: "BAN-01", Quantity: 2}},
		},
	})
	if err != nil {
		t.Fatalf("NewEnvelope: %v", err)
	}

	if err := uc.ReserveForOrder(ctx, "stock.reserve", env); err != nil {
		t.Fatalf("first ReserveForOrder failed: %v", err)
	}
	if err := uc.ReserveForOrder(ctx, "stock.reserve", env); err != nil {
		t.Fatalf("second ReserveForOrder failed: %v", err)
	}

	var reserved int32
	if err := db.InTx(tenantACtx(), appPool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT reserved FROM mini_stock.stock_items WHERE sku = 'BAN-01'").Scan(&reserved)
	}); err != nil {
		t.Fatalf("query reserved: %v", err)
	}
	if reserved != 2 {
		t.Fatalf("got reserved=%d after duplicate event, want 2", reserved)
	}

	var resCount, outboxCount int
	if err := db.InTx(tenantACtx(), appPool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM mini_stock.reservations").Scan(&resCount); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT count(*) FROM mini_stock.outbox WHERE type = $1", outbox.EventReservationHeld).Scan(&outboxCount)
	}); err != nil {
		t.Fatalf("query counts: %v", err)
	}
	if resCount != 1 || outboxCount != 1 {
		t.Fatalf("got reservations=%d outbox=%d, want 1 and 1", resCount, outboxCount)
	}
}

func TestReserve_AC08_ConcurrentLastUnitContention(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	appPool, adminPool := setupStockTestDB(t, ctx)
	uc := usecase.NewStockUsecase(appPool)

	const iterations = 20
	for iter := 1; iter <= iterations; iter++ {
		resetDEN01State(t, ctx, adminPool)

		env1 := mustApprovedEnvelope(t, "DEN-01", 1)
		env2 := mustApprovedEnvelope(t, "DEN-01", 1)

		errs := runConcurrentReserve(ctx, uc, env1, env2)
		for i, err := range errs {
			if err != nil {
				t.Fatalf("iter %d goroutine %d failed: %v", iter, i+1, err)
			}
		}
		assertSingleUnitHeld(t, ctx, appPool, iter)
	}
}

func runConcurrentReserve(ctx context.Context, uc *usecase.StockUsecase, env1, env2 outbox.Envelope) []error {
	startCh := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, 2)
	envs := []outbox.Envelope{env1, env2}

	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startCh
			errs[idx] = uc.ReserveForOrder(ctx, "stock.reserve", envs[idx])
		}(i)
	}
	close(startCh)
	wg.Wait()
	return errs
}

func assertSingleUnitHeld(t *testing.T, ctx context.Context, appPool *pgxpool.Pool, iter int) {
	t.Helper()
	var onHand, reserved int32
	var heldCount, failedCount int

	err := db.InTx(tenantACtx(), appPool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT on_hand, reserved FROM mini_stock.stock_items WHERE sku = 'DEN-01'").Scan(&onHand, &reserved); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM mini_stock.outbox WHERE type = $1", outbox.EventReservationHeld).Scan(&heldCount); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT count(*) FROM mini_stock.outbox WHERE type = $1", outbox.EventReservationFailed).Scan(&failedCount)
	})
	if err != nil {
		t.Fatalf("iter %d verify query: %v", iter, err)
	}
	if reserved > onHand || reserved != 1 {
		t.Fatalf("iter %d invalid stock: on_hand=%d reserved=%d (want reserved=1)", iter, onHand, reserved)
	}
	if heldCount != 1 || failedCount != 1 {
		t.Fatalf("iter %d outbox mismatch: held=%d failed=%d (want 1 and 1)", iter, heldCount, failedCount)
	}
}

func resetDEN01State(t *testing.T, ctx context.Context, adminPool *pgxpool.Pool) {
	t.Helper()
	stmts := []string{
		"DELETE FROM mini_stock.reservation_lines",
		"DELETE FROM mini_stock.reservations",
		"DELETE FROM mini_stock.outbox",
		"DELETE FROM mini_stock.inbox",
		"UPDATE mini_stock.stock_items SET reserved = 0 WHERE sku = 'DEN-01'",
	}
	for _, s := range stmts {
		if _, err := adminPool.Exec(ctx, s); err != nil {
			t.Fatalf("reset statement %q: %v", s, err)
		}
	}
}

func mustApprovedEnvelope(t *testing.T, sku string, qty int32) outbox.Envelope {
	t.Helper()
	orderID := uuid.NewString()
	env, _, err := outbox.NewEnvelope(outbox.EnvelopeInput{
		EventType:     outbox.EventOrderApproved,
		Source:        "order",
		TenantID:      tenantAUUID,
		CorrelationID: orderID,
		Data: outbox.OrderApprovedData{
			OrderID: orderID,
			Lines:   []outbox.OrderLineItem{{SKU: sku, Quantity: qty}},
		},
	})
	if err != nil {
		t.Fatalf("NewEnvelope: %v", err)
	}
	return env
}

func tenantACtx() context.Context {
	return tenant.WithIdentity(context.Background(), tenant.NewIdentity(tenantAUUID, "test", nil))
}

func setupStockTestDB(t *testing.T, ctx context.Context) (*pgxpool.Pool, *pgxpool.Pool) {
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

	testAdminDSN := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", pgUser, pgPass, host, port, testDB)
	testAdminPool, err := db.NewPool(ctx, testAdminDSN)
	if err != nil {
		adminPool.Close()
		t.Fatalf("connect test admin db: %v", err)
	}

	t.Cleanup(func() {
		testAdminPool.Close()
		cleanCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = adminPool.Exec(cleanCtx, "DROP DATABASE IF EXISTS "+testDB+" WITH (FORCE)")
		adminPool.Close()
	})

	migrations := []string{
		filepath.Join(beRoot, "services", "stock", "migrations", "00001_init_stock.sql"),
		filepath.Join(beRoot, "services", "stock", "migrations", "00002_seed_stock.sql"),
		filepath.Join(beRoot, "services", "stock", "migrations", "00003_add_released_reservation_status.sql"),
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
		t.Fatalf("connect mini_app: %v", err)
	}
	t.Cleanup(func() { appPool.Close() })
	return appPool, testAdminPool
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
