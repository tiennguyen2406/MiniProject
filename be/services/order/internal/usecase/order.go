package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/tiennguyen2406/MiniProject/pkg/money"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	"github.com/tiennguyen2406/MiniProject/services/order/internal/domain"
)

const (
	CapOrderCreate  = "order.create"
	CapOrderApprove = "order.approve"
	DefaultListSize = 50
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
		var existing *domain.Order
		retryErr := u.txm.InTx(ctx, func(store OrderStore) error {
			var getErr error
			existing, getErr = store.GetOrderByIdempotencyKey(ctx, id.UserID, idempotencyKey)
			return getErr
		})
		if retryErr != nil {
			return nil, retryErr
		}
		if existing != nil {
			return existing, nil
		}
	}
	if err != nil {
		return nil, err
	}
	return result, nil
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
	order, err := domain.NewOrder(orderID, id.TenantID, code, id.UserID, inputs, prices, u.nowFn())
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
		if err := order.Approve(id.UserID, u.nowFn()); err != nil {
			return err
		}
		if err := store.UpdateOrderDecision(ctx, order); err != nil {
			return fmt.Errorf("update approved order: %w", err)
		}
		updated = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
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
		if err := order.Reject(id.UserID, reason, u.nowFn()); err != nil {
			return err
		}
		if err := store.UpdateOrderDecision(ctx, order); err != nil {
			return fmt.Errorf("update rejected order: %w", err)
		}
		updated = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func extractSKUs(inputs []domain.LineInput) []string {
	skus := make([]string, 0, len(inputs))
	for _, in := range inputs {
		skus = append(skus, in.SKU)
	}
	return skus
}
