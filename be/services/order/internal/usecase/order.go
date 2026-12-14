package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/tiennguyen2406/MiniProject/pkg/inbox"
	"github.com/tiennguyen2406/MiniProject/pkg/money"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	"github.com/tiennguyen2406/MiniProject/services/order/internal/domain"
)

const (
	CapOrderCreate  = "order.create"
	CapOrderApprove = "order.approve"
	DefaultListSize = 50
	eventSource     = "order"
)

// OrderStore defines persistence operations executed inside a tenant-scoped transaction.
type OrderStore interface {
	GetOrderByIdempotencyKey(ctx context.Context, userID string, key uuid.UUID) (*domain.Order, error)
	NextOrderCode(ctx context.Context) (string, error)
	InsertOrder(ctx context.Context, order *domain.Order) error
	SaveIdempotencyKey(ctx context.Context, userID string, key uuid.UUID, orderID uuid.UUID) error
	GetOrderByID(ctx context.Context, id uuid.UUID) (*domain.Order, error)
	GetOrderByIDForUpdate(ctx context.Context, id uuid.UUID) (*domain.Order, error)
	ListOrders(ctx context.Context, limit int32) ([]*domain.Order, error)
	UpdateOrderDecision(ctx context.Context, order *domain.Order) error
	UpdateOrderStatus(ctx context.Context, order *domain.Order) error
	InsertOutbox(ctx context.Context, env outbox.Envelope, payload []byte) error
	InsertAuditLog(ctx context.Context, entry domain.AuditEntry) error
	RecordInbox(ctx context.Context, tenantID uuid.UUID, consumer string, eventID uuid.UUID) (bool, error)
}

// TxManager runs a unit of work inside a single tenant-isolated transaction.
type TxManager interface {
	InTx(ctx context.Context, fn func(store OrderStore) error) error
}

// StockClient fetches authoritative unit prices from StockService.
type StockClient interface {
	GetPrices(ctx context.Context, skus []string) (map[string]money.Money, error)
}

// OrderUsecase implements order creation, query, approval, and rejection workflows.
type OrderUsecase struct {
	txm   TxManager
	stock StockClient
	nowFn func() time.Time
}

// NewOrderUsecase constructs an OrderUsecase with its transaction manager and stock client.
func NewOrderUsecase(txm TxManager, stock StockClient) *OrderUsecase {
	return &OrderUsecase{
		txm:   txm,
		stock: stock,
		nowFn: func() time.Time { return time.Now().UTC() },
	}
}

// CreateOrder creates a new order with idempotency protection and prices fetched from StockService.
func (u *OrderUsecase) CreateOrder(
	ctx context.Context,
	idempotencyKey uuid.UUID,
	inputs []domain.LineInput,
) (*domain.Order, error) {
	id, ok := tenant.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("create order: %w", tenant.ErrMissingTenant)
	}
	if !id.Has(CapOrderCreate) {
		return nil, fmt.Errorf("%w: cần quyền %s", domain.ErrForbidden, CapOrderCreate)
	}
	if idempotencyKey == uuid.Nil {
		return nil, fmt.Errorf("%w: thiếu Idempotency-Key", domain.ErrMissingIdempotencyKey)
	}

	cleanInputs, err := domain.ValidateLineInputs(inputs)
	if err != nil {
		return nil, err
	}
	skus := extractSKUs(cleanInputs)
	prices, err := u.stock.GetPrices(ctx, skus)
	if err != nil {
		return nil, fmt.Errorf("fetch stock prices: %w", err)
	}

	var result *domain.Order
	err = u.txm.InTx(ctx, func(store OrderStore) error {
		existing, err := store.GetOrderByIdempotencyKey(ctx, id.UserID, idempotencyKey)
		if err != nil {
			return fmt.Errorf("check idempotency key: %w", err)
		}
		if existing != nil {
			result = existing
			return nil
		}
		order, err := u.buildAndPersistOrder(ctx, store, id, cleanInputs, prices)
		if err != nil {
			return err
		}
		if err := store.SaveIdempotencyKey(ctx, id.UserID, idempotencyKey, order.ID); err != nil {
			return fmt.Errorf("save idempotency key: %w", err)
		}
		result = order
		return nil
	})
	if errors.Is(err, domain.ErrIdempotencyConflict) {
		return u.lookupIdempotentOrder(ctx, id.UserID, idempotencyKey)
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (u *OrderUsecase) lookupIdempotentOrder(ctx context.Context, userID string, key uuid.UUID) (*domain.Order, error) {
	var existing *domain.Order
	err := u.txm.InTx(ctx, func(store OrderStore) error {
		var getErr error
		existing, getErr = store.GetOrderByIdempotencyKey(ctx, userID, key)
		return getErr
	})
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, domain.ErrNotFound
	}
	return existing, nil
}

func (u *OrderUsecase) buildAndPersistOrder(
	ctx context.Context,
	store OrderStore,
	id tenant.Identity,
	inputs []domain.LineInput,
	prices map[string]money.Money,
) (*domain.Order, error) {
	code, err := store.NextOrderCode(ctx)
	if err != nil {
		return nil, fmt.Errorf("allocate order code: %w", err)
	}
	orderID, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate order id: %w", err)
	}
	order, err := domain.NewOrder(domain.NewOrderParams{
		ID:        orderID,
		TenantID:  id.TenantID,
		Code:      code,
		CreatedBy: id.UserID,
		Inputs:    inputs,
		Prices:    prices,
		Now:       u.nowFn(),
	})
	if err != nil {
		return nil, err
	}
	if err := store.InsertOrder(ctx, order); err != nil {
		return nil, fmt.Errorf("insert order: %w", err)
	}
	return order, nil
}

// GetOrder fetches an order by ID and computes allowed_actions for the caller.
func (u *OrderUsecase) GetOrder(ctx context.Context, orderID uuid.UUID) (*domain.Order, []string, error) {
	id, ok := tenant.FromContext(ctx)
	if !ok {
		return nil, nil, fmt.Errorf("get order: %w", tenant.ErrMissingTenant)
	}
	if !id.Has(CapOrderCreate) && !id.Has(CapOrderApprove) {
		return nil, nil, fmt.Errorf("%w: không có quyền xem đơn", domain.ErrForbidden)
	}

	var order *domain.Order
	err := u.txm.InTx(ctx, func(store OrderStore) error {
		var err error
		order, err = store.GetOrderByID(ctx, orderID)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return order, order.AllowedActions(id.Has(CapOrderApprove), id.UserID), nil
}

// ListOrders returns up to 50 most recent orders for the caller's tenant.
func (u *OrderUsecase) ListOrders(ctx context.Context) ([]*domain.Order, error) {
	id, ok := tenant.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("list orders: %w", tenant.ErrMissingTenant)
	}
	if !id.Has(CapOrderCreate) && !id.Has(CapOrderApprove) {
		return nil, fmt.Errorf("%w: không có quyền xem danh sách đơn", domain.ErrForbidden)
	}

	var orders []*domain.Order
	err := u.txm.InTx(ctx, func(store OrderStore) error {
		var err error
		orders, err = store.ListOrders(ctx, DefaultListSize)
		return err
	})
	if err != nil {
		return nil, err
	}
	return orders, nil
}

// ApproveOrder approves a PENDING_APPROVAL order if the caller has order.approve and is not the creator.
func (u *OrderUsecase) ApproveOrder(ctx context.Context, orderID uuid.UUID) (*domain.Order, error) {
	id, ok := tenant.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("approve order: %w", tenant.ErrMissingTenant)
	}
	if !id.Has(CapOrderApprove) {
		return nil, fmt.Errorf("%w: cần quyền %s", domain.ErrForbidden, CapOrderApprove)
	}

	var updated *domain.Order
	err := u.txm.InTx(ctx, func(store OrderStore) error {
		order, err := store.GetOrderByIDForUpdate(ctx, orderID)
		if err != nil {
			return err
		}
		if order.CreatedBy == id.UserID {
			return fmt.Errorf("%w: người lập không thể tự duyệt đơn của mình", domain.ErrSelfApproval)
		}
		fromStatus := order.Status
		if err := order.Approve(id.UserID, u.nowFn()); err != nil {
			return err
		}
		if err := store.UpdateOrderDecision(ctx, order); err != nil {
			return fmt.Errorf("update approved order: %w", err)
		}
		if err := recordAudit(ctx, store, order, domain.ActionApprove, fromStatus); err != nil {
			return err
		}
		if err := emitOrderApprovedOutbox(ctx, store, order); err != nil {
			return err
		}
		updated = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func emitOrderApprovedOutbox(ctx context.Context, store OrderStore, order *domain.Order) error {
	lines := make([]outbox.OrderLineItem, 0, len(order.Lines))
	for _, l := range order.Lines {
		lines = append(lines, outbox.OrderLineItem{SKU: l.SKU, Quantity: l.Quantity})
	}
	env, payload, err := outbox.NewEnvelope(outbox.EnvelopeInput{
		EventType:     outbox.EventOrderApproved,
		Source:        eventSource,
		TenantID:      order.TenantID,
		CorrelationID: order.ID.String(),
		Data:          outbox.OrderApprovedData{OrderID: order.ID.String(), Lines: lines},
	})
	if err != nil {
		return fmt.Errorf("build order.approved envelope: %w", err)
	}
	if err := store.InsertOutbox(ctx, env, payload); err != nil {
		return fmt.Errorf("insert order.approved outbox: %w", err)
	}
	return nil
}

// HandleReservationResult updates an APPROVED order to RESERVED or OUT_OF_STOCK idempotently via inbox.
func (u *OrderUsecase) HandleReservationResult(
	ctx context.Context,
	consumerName string,
	env outbox.Envelope,
	reserved bool,
) error {
	orderID, err := parseReservationOrderID(env, reserved)
	if err != nil {
		return err
	}

	tenantCtx := tenant.WithIdentity(ctx, tenant.NewIdentity(env.TenantID, "system", nil))
	return u.txm.InTx(tenantCtx, func(store OrderStore) error {
		recorded, err := store.RecordInbox(tenantCtx, env.TenantID, consumerName, env.ID)
		if err != nil {
			return fmt.Errorf("record order inbox: %w", err)
		}
		if !recorded {
			return nil
		}

		order, err := store.GetOrderByIDForUpdate(tenantCtx, orderID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if order.Status != domain.StatusApproved {
			return nil
		}

		if reserved {
			err = order.MarkReserved(u.nowFn())
		} else {
			err = order.MarkOutOfStock(u.nowFn())
		}
		if err != nil {
			return err
		}
		if err := store.UpdateOrderStatus(tenantCtx, order); err != nil {
			return fmt.Errorf("update order status: %w", err)
		}
		return nil
	})
}

func parseReservationOrderID(env outbox.Envelope, reserved bool) (uuid.UUID, error) {
	var rawOrderID string
	if reserved {
		var data outbox.ReservationHeldData
		if err := unmarshalJSONStrict(env.Data, &data); err != nil {
			return uuid.Nil, fmt.Errorf("%w: invalid reservation.held data: %v", inbox.ErrBadEventData, err)
		}
		rawOrderID = data.OrderID
	} else {
		var data outbox.ReservationFailedData
		if err := unmarshalJSONStrict(env.Data, &data); err != nil {
			return uuid.Nil, fmt.Errorf("%w: invalid reservation.failed data: %v", inbox.ErrBadEventData, err)
		}
		rawOrderID = data.OrderID
	}
	orderID, err := uuid.Parse(rawOrderID)
	if err != nil || orderID == uuid.Nil {
		return uuid.Nil, fmt.Errorf("%w: invalid orderId %q", inbox.ErrBadEventData, rawOrderID)
	}
	return orderID, nil
}

// RejectOrder rejects a PENDING_APPROVAL order with a 10..500 Unicode character reason.
func (u *OrderUsecase) RejectOrder(ctx context.Context, orderID uuid.UUID, reason string) (*domain.Order, error) {
	id, ok := tenant.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("reject order: %w", tenant.ErrMissingTenant)
	}
	if !id.Has(CapOrderApprove) {
		return nil, fmt.Errorf("%w: cần quyền %s", domain.ErrForbidden, CapOrderApprove)
	}

	var updated *domain.Order
	err := u.txm.InTx(ctx, func(store OrderStore) error {
		order, err := store.GetOrderByIDForUpdate(ctx, orderID)
		if err != nil {
			return err
		}
		if order.CreatedBy == id.UserID {
			return fmt.Errorf("%w: người lập không thể tự từ chối đơn của mình", domain.ErrSelfApproval)
		}
		fromStatus := order.Status
		if err := order.Reject(id.UserID, reason, u.nowFn()); err != nil {
			return err
		}
		if err := store.UpdateOrderDecision(ctx, order); err != nil {
			return fmt.Errorf("update rejected order: %w", err)
		}
		if err := recordAudit(ctx, store, order, domain.ActionReject, fromStatus); err != nil {
			return err
		}
		updated = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// CancelOrder transitions a RESERVED order to CANCELLED and emits mini.ord.order.cancelled via outbox.
func (u *OrderUsecase) CancelOrder(ctx context.Context, orderID uuid.UUID) (*domain.Order, error) {
	id, ok := tenant.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("cancel order: %w", tenant.ErrMissingTenant)
	}
	if !id.Has(CapOrderApprove) {
		return nil, fmt.Errorf("%w: cần quyền %s", domain.ErrForbidden, CapOrderApprove)
	}

	var updated *domain.Order
	err := u.txm.InTx(ctx, func(store OrderStore) error {
		order, err := store.GetOrderByIDForUpdate(ctx, orderID)
		if err != nil {
			return err
		}
		if err := order.Cancel(u.nowFn()); err != nil {
			return err
		}
		if err := store.UpdateOrderStatus(ctx, order); err != nil {
			return fmt.Errorf("update cancelled order: %w", err)
		}
		if err := emitOrderCancelledOutbox(ctx, store, order); err != nil {
			return err
		}
		updated = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func emitOrderCancelledOutbox(ctx context.Context, store OrderStore, order *domain.Order) error {
	env, payload, err := outbox.NewEnvelope(outbox.EnvelopeInput{
		EventType:     outbox.EventOrderCancelled,
		Source:        eventSource,
		TenantID:      order.TenantID,
		CorrelationID: order.ID.String(),
		Data:          outbox.OrderCancelledData{OrderID: order.ID.String()},
	})
	if err != nil {
		return fmt.Errorf("build order.cancelled envelope: %w", err)
	}
	if err := store.InsertOutbox(ctx, env, payload); err != nil {
		return fmt.Errorf("insert order.cancelled outbox: %w", err)
	}
	return nil
}

func recordAudit(ctx context.Context, store OrderStore, order *domain.Order, action, fromStatus string) error {
	auditID, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("generate audit id: %w", err)
	}
	err = store.InsertAuditLog(ctx, domain.AuditEntry{
		ID:         auditID,
		TenantID:   order.TenantID,
		OrderID:    order.ID,
		Actor:      order.DecidedBy,
		Action:     action,
		FromStatus: fromStatus,
		ToStatus:   order.Status,
		Reason:     order.RejectReason,
		CreatedAt:  order.UpdatedAt,
	})
	if err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return nil
}

func extractSKUs(inputs []domain.LineInput) []string {
	skus := make([]string, 0, len(inputs))
	for _, in := range inputs {
		skus = append(skus, in.SKU)
	}
	return skus
}

func unmarshalJSONStrict(raw []byte, dst any) error {
	return json.Unmarshal(raw, dst)
}
