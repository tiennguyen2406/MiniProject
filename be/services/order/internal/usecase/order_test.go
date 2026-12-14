package usecase_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/tiennguyen2406/MiniProject/pkg/money"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	"github.com/tiennguyen2406/MiniProject/services/order/internal/domain"
	"github.com/tiennguyen2406/MiniProject/services/order/internal/usecase"
)

var testTenantA = uuid.MustParse("11111111-1111-1111-1111-111111111111")

func ctxForUser(userID string, caps ...string) context.Context {
	return tenant.WithIdentity(context.Background(), tenant.NewIdentity(testTenantA, userID, caps))
}

func mustMoney(t *testing.T, amt string) money.Money {
	t.Helper()
	m, err := money.Parse(amt, money.CurrencyVND)
	if err != nil {
		t.Fatalf("parse money %s: %v", amt, err)
	}
	return m
}

func TestCreateOrder_AC01_UsesStockPriceAndExactTotal(t *testing.T) {
	tests := []struct {
		name      string
		prices    map[string]money.Money
		inputs    []domain.LineInput
		wantTotal string
		wantErr   error
	}{
		{
			name: "an creates 2-line order priced from stock",
			prices: map[string]money.Money{
				"BAN-01": mustMoney(t, "1250000.00"),
				"DEN-01": mustMoney(t, "450000.00"),
			},
			inputs: []domain.LineInput{
				{SKU: "BAN-01", Quantity: 2},
				{SKU: "DEN-01", Quantity: 1},
			},
			wantTotal: "2950000.00",
		},
		{
			name: "duplicate sku rejected without summing",
			prices: map[string]money.Money{
				"BAN-01": mustMoney(t, "1250000.00"),
			},
			inputs: []domain.LineInput{
				{SKU: "BAN-01", Quantity: 1},
				{SKU: "BAN-01", Quantity: 2},
			},
			wantErr: domain.ErrDuplicateSKU,
		},
		{
			name: "overflow NUMERIC(18,2) rejected",
			prices: map[string]money.Money{
				"BAN-01": mustMoney(t, "9999999999999999.99"),
			},
			inputs: []domain.LineInput{
				{SKU: "BAN-01", Quantity: 2},
			},
			wantErr: domain.ErrMoneyOverflow,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := newMemoryStore()
			uc := usecase.NewOrderUsecase(store, &stubStockClient{prices: tc.prices})

			order, err := uc.CreateOrder(ctxForUser("an", usecase.CapOrderCreate), uuid.New(), tc.inputs)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got err %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if order.Status != domain.StatusPendingApproval {
				t.Fatalf("got status %s, want PENDING_APPROVAL", order.Status)
			}
			if order.TotalAmount.String() != tc.wantTotal {
				t.Fatalf("got total %s, want %s", order.TotalAmount.String(), tc.wantTotal)
			}
			if order.Code != "DH-000001" {
				t.Fatalf("got code %s, want DH-000001", order.Code)
			}
		})
	}
}

func TestApprove_AC02_MissingApproveCapabilityDenied(t *testing.T) {
	store := newMemoryStore()
	uc := usecase.NewOrderUsecase(store, &stubStockClient{
		prices: map[string]money.Money{"BAN-01": mustMoney(t, "1250000.00")},
	})

	created, err := uc.CreateOrder(ctxForUser("binh", usecase.CapOrderCreate, usecase.CapOrderApprove), uuid.New(), []domain.LineInput{
		{SKU: "BAN-01", Quantity: 1},
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

	anCtx := ctxForUser("an", usecase.CapOrderCreate)
	if _, err := uc.ApproveOrder(anCtx, created.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("got err %v, want ErrForbidden", err)
	}
	_, allowed, err := uc.GetOrder(anCtx, created.ID)
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	if len(allowed) != 0 {
		t.Fatalf("expected empty allowed_actions for an, got %v", allowed)
	}
}

func TestApprove_AC03_SelfApprovalDenied(t *testing.T) {
	store := newMemoryStore()
	uc := usecase.NewOrderUsecase(store, &stubStockClient{
		prices: map[string]money.Money{"BAN-01": mustMoney(t, "1250000.00")},
	})

	binhCtx := ctxForUser("binh", usecase.CapOrderCreate, usecase.CapOrderApprove)
	created, err := uc.CreateOrder(binhCtx, uuid.New(), []domain.LineInput{
		{SKU: "BAN-01", Quantity: 1},
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

	if _, err := uc.ApproveOrder(binhCtx, created.ID); !errors.Is(err, domain.ErrSelfApproval) {
		t.Fatalf("got err %v, want ErrSelfApproval", err)
	}
	got, allowed, err := uc.GetOrder(binhCtx, created.ID)
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	if got.Status != domain.StatusPendingApproval {
		t.Fatalf("got status %s, want PENDING_APPROVAL", got.Status)
	}
	if len(allowed) != 0 {
		t.Fatalf("expected empty allowed_actions for creator, got %v", allowed)
	}
}

func TestApprove_AC09_InvalidTransitionFromRejected(t *testing.T) {
	tests := []struct {
		name          string
		initialStatus string
	}{
		{name: "approve rejected order", initialStatus: domain.StatusRejected},
		{name: "approve already approved order", initialStatus: domain.StatusApproved},
		{name: "approve reserved order", initialStatus: domain.StatusReserved},
		{name: "approve out_of_stock order", initialStatus: domain.StatusOutOfStock},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := newMemoryStore()
			orderID := uuid.New()
			store.orders[orderID] = &domain.Order{
				ID:        orderID,
				TenantID:  testTenantA,
				Code:      "DH-000001",
				Status:    tc.initialStatus,
				CreatedBy: "an",
				CreatedAt: time.Now().UTC(),
				UpdatedAt: time.Now().UTC(),
			}

			uc := usecase.NewOrderUsecase(store, &stubStockClient{})
			chiCtx := ctxForUser("chi", usecase.CapOrderApprove)
			if _, err := uc.ApproveOrder(chiCtx, orderID); !errors.Is(err, domain.ErrInvalidTransition) {
				t.Fatalf("got err %v, want ErrInvalidTransition", err)
			}
		})
	}
}

func TestReject_AC11_ReasonUnicodeRuneLength(t *testing.T) {
	tests := []struct {
		name    string
		reason  string
		wantErr error
	}{
		{
			name:    "8 unicode chars (11 bytes) rejected",
			reason:  "Hết hàng",
			wantErr: domain.ErrInvalidInput,
		},
		{
			name:   "14 unicode chars accepted",
			reason: "Hết hàng rồi ạ",
		},
		{
			name:   "500 Vietnamese accented chars accepted",
			reason: strings.Repeat("á", 500),
		},
		{
			name:    "501 Vietnamese accented chars rejected",
			reason:  strings.Repeat("á", 501),
			wantErr: domain.ErrInvalidInput,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := newMemoryStore()
			orderID := uuid.New()
			store.orders[orderID] = &domain.Order{
				ID:        orderID,
				TenantID:  testTenantA,
				Code:      "DH-000001",
				Status:    domain.StatusPendingApproval,
				CreatedBy: "an",
				CreatedAt: time.Now().UTC(),
				UpdatedAt: time.Now().UTC(),
			}

			uc := usecase.NewOrderUsecase(store, &stubStockClient{})
			chiCtx := ctxForUser("chi", usecase.CapOrderApprove)
			got, err := uc.RejectOrder(chiCtx, orderID, tc.reason)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got err %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got.Status != domain.StatusRejected {
				t.Fatalf("got status %s, want REJECTED", got.Status)
			}
		})
	}
}

func TestCancel_EX01_ReservedOrderCancelledAndInvalidFromPending(t *testing.T) {
	store := newMemoryStore()
	reservedID := uuid.New()
	pendingID := uuid.New()
	store.orders[reservedID] = &domain.Order{
		ID:        reservedID,
		TenantID:  testTenantA,
		Code:      "DH-000001",
		Status:    domain.StatusReserved,
		CreatedBy: "an",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	store.orders[pendingID] = &domain.Order{
		ID:        pendingID,
		TenantID:  testTenantA,
		Code:      "DH-000002",
		Status:    domain.StatusPendingApproval,
		CreatedBy: "an",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	uc := usecase.NewOrderUsecase(store, &stubStockClient{})
	chiCtx := ctxForUser("chi", usecase.CapOrderApprove)

	if _, err := uc.CancelOrder(chiCtx, pendingID); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("expected ErrInvalidTransition cancelling PENDING_APPROVAL order, got %v", err)
	}

	cancelled, err := uc.CancelOrder(chiCtx, reservedID)
	if err != nil {
		t.Fatalf("CancelOrder failed: %v", err)
	}
	if cancelled.Status != domain.StatusCancelled {
		t.Fatalf("got status %s, want CANCELLED", cancelled.Status)
	}
	if len(store.outbox) != 1 || store.outbox[0].Type != outbox.EventOrderCancelled {
		t.Fatalf("expected 1 order.cancelled outbox event, got %+v", store.outbox)
	}
}

type stubStockClient struct {
	prices map[string]money.Money
}

func (s *stubStockClient) GetPrices(_ context.Context, skus []string) (map[string]money.Money, error) {
	out := make(map[string]money.Money, len(skus))
	for _, sku := range skus {
		p, ok := s.prices[sku]
		if !ok {
			return nil, fmt.Errorf("missing sku %s", sku)
		}
		out[sku] = p
	}
	return out, nil
}

type memoryStore struct {
	counter int64
	orders  map[uuid.UUID]*domain.Order
	idem    map[string]uuid.UUID
	outbox  []outbox.Envelope
	audits  []domain.AuditEntry
	inbox   map[string]struct{}
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		orders: make(map[uuid.UUID]*domain.Order),
		idem:   make(map[string]uuid.UUID),
		inbox:  make(map[string]struct{}),
	}
}

func (m *memoryStore) InTx(_ context.Context, fn func(store usecase.OrderStore) error) error {
	return fn(m)
}

func (m *memoryStore) GetOrderByIdempotencyKey(_ context.Context, userID string, key uuid.UUID) (*domain.Order, error) {
	id, ok := m.idem[userID+":"+key.String()]
	if !ok {
		return nil, nil
	}
	return m.orders[id], nil
}

func (m *memoryStore) NextOrderCode(_ context.Context) (string, error) {
	m.counter++
	return fmt.Sprintf("DH-%06d", m.counter), nil
}

func (m *memoryStore) InsertOrder(_ context.Context, order *domain.Order) error {
	m.orders[order.ID] = order
	return nil
}

func (m *memoryStore) SaveIdempotencyKey(_ context.Context, userID string, key uuid.UUID, orderID uuid.UUID) error {
	m.idem[userID+":"+key.String()] = orderID
	return nil
}

func (m *memoryStore) GetOrderByID(_ context.Context, id uuid.UUID) (*domain.Order, error) {
	o, ok := m.orders[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return o, nil
}

func (m *memoryStore) GetOrderByIDForUpdate(ctx context.Context, id uuid.UUID) (*domain.Order, error) {
	return m.GetOrderByID(ctx, id)
}

func (m *memoryStore) ListOrders(_ context.Context, _ int32) ([]*domain.Order, error) {
	out := make([]*domain.Order, 0, len(m.orders))
	for _, o := range m.orders {
		out = append(out, o)
	}
	return out, nil
}

func (m *memoryStore) UpdateOrderDecision(_ context.Context, order *domain.Order) error {
	m.orders[order.ID] = order
	return nil
}

func (m *memoryStore) UpdateOrderStatus(_ context.Context, order *domain.Order) error {
	m.orders[order.ID] = order
	return nil
}

func (m *memoryStore) InsertOutbox(_ context.Context, env outbox.Envelope, _ []byte) error {
	m.outbox = append(m.outbox, env)
	return nil
}

func (m *memoryStore) InsertAuditLog(_ context.Context, entry domain.AuditEntry) error {
	m.audits = append(m.audits, entry)
	return nil
}

func (m *memoryStore) RecordInbox(_ context.Context, tenantID uuid.UUID, consumer string, eventID uuid.UUID) (bool, error) {
	k := tenantID.String() + ":" + consumer + ":" + eventID.String()
	if _, exists := m.inbox[k]; exists {
		return false, nil
	}
	m.inbox[k] = struct{}{}
	return true, nil
}
