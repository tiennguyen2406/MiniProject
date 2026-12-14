//go:build integration

package integration_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	orderv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/order/v1"
	stockv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/stock/v1"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
)

func TestSaga_EX02_RelayOffApproveThenRelayOnReserved(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	beRoot := findBERoot(t)
	loadDotEnv(filepath.Join(beRoot, ".env"))
	appDSN, relayDSN := setupSagaTestDB(t, ctx, beRoot)
	natsURL := envOr("NATS_URL", "nats://127.0.0.1:4222")
	resetJetStream(t, ctx, natsURL)

	tmpDir := t.TempDir()
	stockBin := buildBinary(t, beRoot, filepath.Join(tmpDir, "stock.exe"), "./services/stock/cmd/server")
	orderBin := buildBinary(t, beRoot, filepath.Join(tmpDir, "order.exe"), "./services/order/cmd/server")

	stockAddr := freeLocalAddr(t)
	baseEnv := append(os.Environ(),
		"MINI_APP_DSN="+appDSN,
		"MINI_RELAY_DSN="+relayDSN,
		"NATS_URL="+natsURL,
		"STOCK_GRPC_ADDR="+stockAddr,
	)
	startProcess(t, stockBin, beRoot, baseEnv, stockAddr)
	stockClient := stockv1.NewStockServiceClient(dialGRPC(t, stockAddr))

	orderAddr1 := freeLocalAddr(t)
	orderEnvOff := withEnvOverrides(baseEnv, "ORDER_GRPC_ADDR="+orderAddr1, "OUTBOX_RELAY_ENABLED=false")
	stopOrder := startProcess(t, orderBin, beRoot, orderEnvOff, orderAddr1)
	time.Sleep(300 * time.Millisecond)

	orderClient1 := orderv1.NewOrderServiceClient(dialGRPC(t, orderAddr1))
	orderID := createAndApproveSampleOrder(t, ctx, orderClient1)
	chiCtx := withUserAndKey(ctx, "chi", []string{"order.approve"}, "")
	verifyPendingOutboxWhileRelayOff(t, chiCtx, orderClient1, orderID, relayDSN)
	assertReservedQuantities(t, chiCtx, stockClient, map[string]int32{"BAN-01": 0, "GHE-01": 0})

	stopOrder()

	orderAddr2 := freeLocalAddr(t)
	orderEnvOn := withEnvOverrides(baseEnv, "ORDER_GRPC_ADDR="+orderAddr2, "OUTBOX_RELAY_ENABLED=true")
	startProcess(t, orderBin, beRoot, orderEnvOn, orderAddr2)
	orderClient2 := orderv1.NewOrderServiceClient(dialGRPC(t, orderAddr2))

	got := pollOrderUntilNotApproved(t, chiCtx, orderClient2, orderID)
	if got.GetStatus() != orderv1.OrderStatus_ORDER_STATUS_RESERVED {
		t.Fatalf("got order status %v after relay restart, want ORDER_STATUS_RESERVED", got.GetStatus())
	}
	assertReservedQuantities(t, chiCtx, stockClient, map[string]int32{"BAN-01": 2, "GHE-01": 1})
	if pending := countUnpublishedOrderOutbox(t, chiCtx, relayDSN); pending != 0 {
		t.Fatalf("expected 0 unpublished outbox rows after relay restart, got %d", pending)
	}
}

func withEnvOverrides(base []string, extra ...string) []string {
	out := make([]string, 0, len(base)+len(extra))
	out = append(out, base...)
	return append(out, extra...)
}

func verifyPendingOutboxWhileRelayOff(
	t *testing.T,
	ctx context.Context,
	orderClient orderv1.OrderServiceClient,
	orderID string,
	relayDSN string,
) {
	t.Helper()
	// Wait over two 500ms relay cycles to prove outbox does not emit while disabled.
	time.Sleep(1200 * time.Millisecond)
	stillApproved, err := orderClient.GetOrder(ctx, &orderv1.GetOrderRequest{Id: orderID})
	if err != nil {
		t.Fatalf("GetOrder while relay off failed: %v", err)
	}
	if stillApproved.GetOrder().GetStatus() != orderv1.OrderStatus_ORDER_STATUS_APPROVED {
		t.Fatalf("expected ORDER_STATUS_APPROVED while relay off, got %v", stillApproved.GetOrder().GetStatus())
	}
	if pending := countUnpublishedOrderOutbox(t, ctx, relayDSN); pending != 1 {
		t.Fatalf("expected 1 unpublished outbox row while relay off, got %d", pending)
	}
}

func createAndApproveSampleOrder(
	t *testing.T,
	ctx context.Context,
	client orderv1.OrderServiceClient,
) string {
	t.Helper()
	anCtx := withUserAndKey(ctx, "an", []string{"order.create"}, uuid.NewString())
	created, err := client.CreateOrder(anCtx, &orderv1.CreateOrderRequest{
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
	if _, err := client.ApproveOrder(chiCtx, &orderv1.ApproveOrderRequest{Id: orderID}); err != nil {
		t.Fatalf("ApproveOrder failed: %v", err)
	}
	return orderID
}

func countUnpublishedOrderOutbox(t *testing.T, ctx context.Context, relayDSN string) int {
	t.Helper()
	pool, err := db.NewPool(ctx, relayDSN)
	if err != nil {
		t.Fatalf("connect relay postgres: %v", err)
	}
	defer pool.Close()

	var count int
	err = pool.QueryRow(
		ctx,
		`SELECT count(*) FROM mini_order.outbox WHERE published_at IS NULL AND type = 'mini.ord.order.approved'`,
	).Scan(&count)
	if err != nil {
		t.Fatalf("query mini_order.outbox failed: %v", err)
	}
	return count
}

func assertReservedQuantities(
	t *testing.T,
	ctx context.Context,
	client stockv1.StockServiceClient,
	want map[string]int32,
) {
	t.Helper()
	resp, err := client.ListItems(ctx, &stockv1.ListItemsRequest{})
	if err != nil {
		t.Fatalf("Stock ListItems failed: %v", err)
	}
	got := make(map[string]int32, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		got[it.GetSku()] = it.GetReserved()
	}
	for sku, expected := range want {
		if got[sku] != expected {
			t.Fatalf("unexpected reserved quantity for %s: got %d, want %d (all=%+v)", sku, got[sku], expected, got)
		}
	}
}
