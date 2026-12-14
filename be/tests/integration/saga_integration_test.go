//go:build integration

package integration_test

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	orderv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/order/v1"
	stockv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/stock/v1"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

const tenantAID = "11111111-1111-1111-1111-111111111111"

func TestSaga_AC05_ApproveSufficientStockReserved(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	orderClient, stockClient := startSagaStack(t, ctx)

	anCtx := withUserAndKey(ctx, "an", []string{"order.create"}, uuid.NewString())
	created, err := orderClient.CreateOrder(anCtx, &orderv1.CreateOrderRequest{
		Lines: []*orderv1.CreateOrderLineInput{
			{Sku: "BAN-01", Quantity: 2},
			{Sku: "GHE-01", Quantity: 1},
		},
	})
	if err != nil {
		t.Fatalf("CreateOrder failed: %v", err)
	}
	orderID := created.GetOrder().GetId()

	chiCtx := withUserAndKey(ctx, "chi", []string{"order.approve"}, "")
	if _, err := orderClient.ApproveOrder(chiCtx, &orderv1.ApproveOrderRequest{Id: orderID}); err != nil {
		t.Fatalf("ApproveOrder failed: %v", err)
	}

	got := pollOrderUntilNotApproved(t, chiCtx, orderClient, orderID)
	if got.GetStatus() != orderv1.OrderStatus_ORDER_STATUS_RESERVED {
		t.Fatalf("got order status %v, want ORDER_STATUS_RESERVED", got.GetStatus())
	}

	itemsResp, err := stockClient.ListItems(chiCtx, &stockv1.ListItemsRequest{})
	if err != nil {
		t.Fatalf("Stock ListItems failed: %v", err)
	}
	reservedBySKU := map[string]int32{}
	for _, it := range itemsResp.GetItems() {
		reservedBySKU[it.GetSku()] = it.GetReserved()
	}
	if reservedBySKU["BAN-01"] != 2 || reservedBySKU["GHE-01"] != 1 {
		t.Fatalf("unexpected reserved quantities: %+v (want BAN-01=2, GHE-01=1)", reservedBySKU)
	}
}

func TestSaga_AC06_ApproveInsufficientStockOutOfStock(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	orderClient, stockClient := startSagaStack(t, ctx)

	// BAN-01 has 10 available, DEN-01 only has 1 available -> requesting 2 DEN-01 must fail all-or-nothing.
	anCtx := withUserAndKey(ctx, "an", []string{"order.create"}, uuid.NewString())
	created, err := orderClient.CreateOrder(anCtx, &orderv1.CreateOrderRequest{
		Lines: []*orderv1.CreateOrderLineInput{
			{Sku: "BAN-01", Quantity: 2},
			{Sku: "DEN-01", Quantity: 2},
		},
	})
	if err != nil {
		t.Fatalf("CreateOrder failed: %v", err)
	}
	orderID := created.GetOrder().GetId()

	chiCtx := withUserAndKey(ctx, "chi", []string{"order.approve"}, "")
	if _, err := orderClient.ApproveOrder(chiCtx, &orderv1.ApproveOrderRequest{Id: orderID}); err != nil {
		t.Fatalf("ApproveOrder failed: %v", err)
	}

	got := pollOrderUntilNotApproved(t, chiCtx, orderClient, orderID)
	if got.GetStatus() != orderv1.OrderStatus_ORDER_STATUS_OUT_OF_STOCK {
		t.Fatalf("got order status %v, want ORDER_STATUS_OUT_OF_STOCK", got.GetStatus())
	}

	itemsResp, err := stockClient.ListItems(chiCtx, &stockv1.ListItemsRequest{})
	if err != nil {
		t.Fatalf("Stock ListItems failed: %v", err)
	}
	for _, it := range itemsResp.GetItems() {
		if it.GetReserved() != 0 {
			t.Fatalf("expected 0 reserved for %s on OUT_OF_STOCK order, got %d", it.GetSku(), it.GetReserved())
		}
	}
}

func TestSaga_EX01_CancelReservedOrderReleasesStock(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	orderClient, stockClient := startSagaStack(t, ctx)

	anCtx := withUserAndKey(ctx, "an", []string{"order.create"}, uuid.NewString())
	created, err := orderClient.CreateOrder(anCtx, &orderv1.CreateOrderRequest{
		Lines: []*orderv1.CreateOrderLineInput{
			{Sku: "BAN-01", Quantity: 2},
			{Sku: "GHE-01", Quantity: 1},
		},
	})
	if err != nil {
		t.Fatalf("CreateOrder failed: %v", err)
	}
	orderID := created.GetOrder().GetId()

	chiCtx := withUserAndKey(ctx, "chi", []string{"order.approve"}, "")
	if _, err := orderClient.ApproveOrder(chiCtx, &orderv1.ApproveOrderRequest{Id: orderID}); err != nil {
		t.Fatalf("ApproveOrder failed: %v", err)
	}
	reservedOrder := pollOrderUntilNotApproved(t, chiCtx, orderClient, orderID)
	if reservedOrder.GetStatus() != orderv1.OrderStatus_ORDER_STATUS_RESERVED {
		t.Fatalf("got status %v, want ORDER_STATUS_RESERVED", reservedOrder.GetStatus())
	}

	cancelResp, err := orderClient.CancelOrder(chiCtx, &orderv1.CancelOrderRequest{Id: orderID})
	if err != nil {
		t.Fatalf("CancelOrder failed: %v", err)
	}
	if cancelResp.GetOrder().GetStatus() != orderv1.OrderStatus_ORDER_STATUS_CANCELLED {
		t.Fatalf("got status %v, want ORDER_STATUS_CANCELLED", cancelResp.GetOrder().GetStatus())
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		itemsResp, err := stockClient.ListItems(chiCtx, &stockv1.ListItemsRequest{})
		if err != nil {
			t.Fatalf("Stock ListItems failed: %v", err)
		}
		allZero := true
		for _, it := range itemsResp.GetItems() {
			if it.GetReserved() != 0 {
				allZero = false
				break
			}
		}
		if allZero {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for stock reserved quantities to be released after cancelling order %s", orderID)
}

func pollOrderUntilNotApproved(
	t *testing.T,
	ctx context.Context,
	client orderv1.OrderServiceClient,
	orderID string,
) *orderv1.Order {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.GetOrder(ctx, &orderv1.GetOrderRequest{Id: orderID})
		if err != nil {
			t.Fatalf("GetOrder failed: %v", err)
		}
		st := resp.GetOrder().GetStatus()
		if st != orderv1.OrderStatus_ORDER_STATUS_APPROVED && st != orderv1.OrderStatus_ORDER_STATUS_PENDING_APPROVAL {
			return resp.GetOrder()
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for order %s reservation result", orderID)
	return nil
}

func startSagaStack(t *testing.T, ctx context.Context) (orderv1.OrderServiceClient, stockv1.StockServiceClient) {
	t.Helper()
	beRoot := findBERoot(t)
	loadDotEnv(filepath.Join(beRoot, ".env"))

	appDSN, relayDSN := setupSagaTestDB(t, ctx, beRoot)
	natsURL := envOr("NATS_URL", "nats://127.0.0.1:4222")
	resetJetStream(t, ctx, natsURL)

	stockAddr := freeLocalAddr(t)
	orderAddr := freeLocalAddr(t)

	tmpDir := t.TempDir()
	stockBin := buildBinary(t, beRoot, filepath.Join(tmpDir, "stock.exe"), "./services/stock/cmd/server")
	orderBin := buildBinary(t, beRoot, filepath.Join(tmpDir, "order.exe"), "./services/order/cmd/server")

	env := append(os.Environ(),
		"MINI_APP_DSN="+appDSN,
		"MINI_RELAY_DSN="+relayDSN,
		"NATS_URL="+natsURL,
		"STOCK_GRPC_ADDR="+stockAddr,
		"ORDER_GRPC_ADDR="+orderAddr,
	)

	startProcess(t, stockBin, beRoot, env, stockAddr)
	startProcess(t, orderBin, beRoot, env, orderAddr)
	// Allow pull consumers to register subscriptions before firing events.
	time.Sleep(300 * time.Millisecond)

	orderConn := dialGRPC(t, orderAddr)
	stockConn := dialGRPC(t, stockAddr)
	return orderv1.NewOrderServiceClient(orderConn), stockv1.NewStockServiceClient(stockConn)
}

func resetJetStream(t *testing.T, ctx context.Context, natsURL string) {
	t.Helper()
	nc, err := nats.Connect(natsURL)
	if err != nil {
		t.Fatalf("connect nats %s: %v", natsURL, err)
	}
	defer nc.Close()

	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatalf("jetstream new: %v", err)
	}
	stream, err := outbox.EnsureStream(ctx, js)
	if err != nil {
		t.Fatalf("ensure stream: %v", err)
	}
	if err := stream.Purge(ctx); err != nil {
		t.Fatalf("purge stream: %v", err)
	}
	for _, cname := range []string{"stock-reserve", "order-reservation-result"} {
		_ = js.DeleteConsumer(ctx, outbox.StreamName, cname)
	}
}

func setupSagaTestDB(t *testing.T, ctx context.Context, beRoot string) (string, string) {
	t.Helper()
	host := envOr("POSTGRES_HOST", "127.0.0.1")
	port := envOr("POSTGRES_PORT", "5432")
	pgUser := envOr("POSTGRES_USER", "postgres")
	pgPass := os.Getenv("POSTGRES_PASSWORD")
	adminDB := envOr("POSTGRES_DB", "neo_mini")
	appUser := envOr("MINI_APP_USER", "mini_app")
	appPass := os.Getenv("MINI_APP_PASSWORD")
	relayUser := envOr("MINI_RELAY_USER", "mini_relay")
	relayPass := os.Getenv("MINI_RELAY_PASSWORD")
	if pgPass == "" || appPass == "" || relayPass == "" {
		t.Fatal("POSTGRES_PASSWORD, MINI_APP_PASSWORD, and MINI_RELAY_PASSWORD must be set")
	}

	adminDSN := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", pgUser, pgPass, host, port, adminDB)
	adminPool, err := db.NewPool(ctx, adminDSN)
	if err != nil {
		t.Fatalf("connect admin postgres: %v", err)
	}

	testDB := "neo_mini_saga_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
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
		if _, err := testAdminPool.Exec(ctx, extractGooseUp(t, m)); err != nil {
			t.Fatalf("apply migration %s: %v", m, err)
		}
	}

	appDSN := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", appUser, appPass, host, port, testDB)
	relayDSN := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", relayUser, relayPass, host, port, testDB)
	return appDSN, relayDSN
}

func buildBinary(t *testing.T, beRoot, outPath, pkg string) string {
	t.Helper()
	cmd := exec.Command("go", "build", "-o", outPath, pkg)
	cmd.Dir = beRoot
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("build %s failed: %v\n%s", pkg, err, out.String())
	}
	return outPath
}

func startProcess(t *testing.T, binPath, workDir string, env []string, grpcAddr string) func() {
	t.Helper()
	cmd := exec.Command(binPath)
	cmd.Dir = workDir
	cmd.Env = env
	var logs bytes.Buffer
	cmd.Stdout = &logs
	cmd.Stderr = &logs
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", binPath, err)
	}
	var once sync.Once
	stop := func() {
		once.Do(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
	}
	t.Cleanup(stop)

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", grpcAddr, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return stop
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("%s did not listen on %s in time; logs:\n%s", binPath, grpcAddr, logs.String())
	return stop
}

func dialGRPC(t *testing.T, addr string) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial %s: %v", addr, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func freeLocalAddr(t *testing.T) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate free port: %v", err)
	}
	addr := lis.Addr().String()
	_ = lis.Close()
	return addr
}

func withUserAndKey(ctx context.Context, userID string, caps []string, idemKey string) context.Context {
	out := tenant.AppendToOutgoingContext(ctx, tenant.NewIdentity(uuid.MustParse(tenantAID), userID, caps))
	if idemKey != "" {
		out = metadata.AppendToOutgoingContext(out, "x-idempotency-key", idemKey)
	}
	return out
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
