package repo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
	"github.com/tiennguyen2406/MiniProject/pkg/money"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
	"github.com/tiennguyen2406/MiniProject/services/order/internal/domain"
	"github.com/tiennguyen2406/MiniProject/services/order/internal/usecase"
)

// PgTxManager runs OrderStore operations inside a tenant-scoped PostgreSQL transaction.
type PgTxManager struct {
	pool *pgxpool.Pool
}

// NewPgTxManager constructs a PgTxManager.
func NewPgTxManager(pool *pgxpool.Pool) *PgTxManager {
	return &PgTxManager{pool: pool}
}

// InTx opens a tenant-isolated transaction and passes a PgOrderStore to fn.
func (m *PgTxManager) InTx(ctx context.Context, fn func(store usecase.OrderStore) error) error {
	return db.InTx(ctx, m.pool, func(tx pgx.Tx) error {
		return fn(&PgOrderStore{q: New(tx)})
	})
}

// PgOrderStore implements usecase.OrderStore using sqlc-generated Queries.
type PgOrderStore struct {
	q *Queries
}

func (s *PgOrderStore) GetOrderByIdempotencyKey(ctx context.Context, userID string, key uuid.UUID) (*domain.Order, error) {
	orderID, err := s.q.GetIdempotencyOrderID(ctx, GetIdempotencyOrderIDParams{
		UserID: userID,
		Key:    key,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query idempotency key: %w", err)
	}
	return s.GetOrderByID(ctx, orderID)
}

func (s *PgOrderStore) NextOrderCode(ctx context.Context) (string, error) {
	no, err := s.q.NextOrderNumber(ctx)
	if err != nil {
		return "", fmt.Errorf("next order number: %w", err)
	}
	return fmt.Sprintf("DH-%06d", no), nil
}

func (s *PgOrderStore) InsertOrder(ctx context.Context, order *domain.Order) error {
	err := s.q.InsertOrder(ctx, InsertOrderParams{
		ID:           order.ID,
		TenantID:     order.TenantID,
		Code:         order.Code,
		Status:       order.Status,
		CreatedBy:    order.CreatedBy,
		TotalAmount:  order.TotalAmount.Decimal(),
		CurrencyCode: order.TotalAmount.CurrencyCode(),
		CreatedAt:    order.CreatedAt.UTC(),
		UpdatedAt:    order.UpdatedAt.UTC(),
	})
	if err != nil {
		return fmt.Errorf("insert order row: %w", err)
	}
	for _, line := range order.Lines {
		err := s.q.InsertOrderLine(ctx, InsertOrderLineParams{
			ID:         line.ID,
			TenantID:   order.TenantID,
			OrderID:    order.ID,
			Sku:        line.SKU,
			Quantity:   line.Quantity,
			UnitPrice:  line.UnitPrice.Decimal(),
			LineAmount: line.LineAmount.Decimal(),
		})
		if err != nil {
			return fmt.Errorf("insert order line %s: %w", line.SKU, err)
		}
	}
	return nil
}

func (s *PgOrderStore) SaveIdempotencyKey(ctx context.Context, userID string, key uuid.UUID, orderID uuid.UUID) error {
	err := s.q.SaveIdempotencyKey(ctx, SaveIdempotencyKeyParams{
		UserID:    userID,
		Key:       key,
		OrderID:   orderID,
		CreatedAt: time.Now().UTC(),
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrIdempotencyConflict
	}
	if err != nil {
		return fmt.Errorf("insert idempotency key: %w", err)
	}
	return nil
}

func (s *PgOrderStore) GetOrderByID(ctx context.Context, id uuid.UUID) (*domain.Order, error) {
	row, err := s.q.GetOrderByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get order: %w", err)
	}
	return s.hydrateOrder(ctx, row)
}

func (s *PgOrderStore) GetOrderByIDForUpdate(ctx context.Context, id uuid.UUID) (*domain.Order, error) {
	row, err := s.q.GetOrderByIDForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get order for update: %w", err)
	}
	return s.hydrateOrder(ctx, row)
}

func (s *PgOrderStore) ListOrders(ctx context.Context, limit int32) ([]*domain.Order, error) {
	rows, err := s.q.ListOrders(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	out := make([]*domain.Order, 0, len(rows))
	for _, row := range rows {
		o, err := toDomainOrder(row, nil)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

func (s *PgOrderStore) UpdateOrderDecision(ctx context.Context, order *domain.Order) error {
	return s.q.UpdateOrderDecision(ctx, UpdateOrderDecisionParams{
		ID:           order.ID,
		Status:       order.Status,
		DecidedBy:    pgtype.Text{String: order.DecidedBy, Valid: order.DecidedBy != ""},
		RejectReason: pgtype.Text{String: order.RejectReason, Valid: order.RejectReason != ""},
		UpdatedAt:    order.UpdatedAt.UTC(),
	})
}

func (s *PgOrderStore) UpdateOrderStatus(ctx context.Context, order *domain.Order) error {
	return s.q.UpdateOrderStatus(ctx, UpdateOrderStatusParams{
		ID:        order.ID,
		Status:    order.Status,
		UpdatedAt: order.UpdatedAt.UTC(),
	})
}

func (s *PgOrderStore) InsertOutbox(ctx context.Context, env outbox.Envelope, payload []byte) error {
	return s.q.InsertOutbox(ctx, InsertOutboxParams{
		ID:        env.ID,
		TenantID:  env.TenantID,
		Type:      env.Type,
		Payload:   payload,
		CreatedAt: env.OccurredAt.UTC(),
	})
}

func (s *PgOrderStore) InsertAuditLog(ctx context.Context, entry domain.AuditEntry) error {
	return s.q.InsertAuditLog(ctx, InsertAuditLogParams{
		ID:         entry.ID,
		TenantID:   entry.TenantID,
		OrderID:    entry.OrderID,
		Actor:      entry.Actor,
		Action:     entry.Action,
		FromStatus: entry.FromStatus,
		ToStatus:   entry.ToStatus,
		Reason:     pgtype.Text{String: entry.Reason, Valid: entry.Reason != ""},
		CreatedAt:  entry.CreatedAt.UTC(),
	})
}

func (s *PgOrderStore) RecordInbox(
	ctx context.Context,
	tenantID uuid.UUID,
	consumer string,
	eventID uuid.UUID,
) (bool, error) {
	rows, err := s.q.RecordInbox(ctx, RecordInboxParams{
		TenantID: tenantID,
		Consumer: consumer,
		EventID:  eventID,
	})
	if err != nil {
		return false, fmt.Errorf("record inbox: %w", err)
	}
	return rows == 1, nil
}

func (s *PgOrderStore) hydrateOrder(ctx context.Context, row MiniOrderOrder) (*domain.Order, error) {
	lineRows, err := s.q.ListOrderLinesByOrderID(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("list order lines: %w", err)
	}
	return toDomainOrder(row, lineRows)
}

func toDomainOrder(row MiniOrderOrder, lineRows []MiniOrderOrderLine) (*domain.Order, error) {
	code := strings.TrimSpace(row.CurrencyCode)
	total, err := money.FromDecimal(row.TotalAmount, code)
	if err != nil {
		return nil, err
	}
	lines := make([]domain.OrderLine, 0, len(lineRows))
	for _, lr := range lineRows {
		up, err := money.FromDecimal(lr.UnitPrice, code)
		if err != nil {
			return nil, err
		}
		la, err := money.FromDecimal(lr.LineAmount, code)
		if err != nil {
			return nil, err
		}
		lines = append(lines, domain.OrderLine{
			ID:         lr.ID,
			SKU:        lr.Sku,
			Quantity:   lr.Quantity,
			UnitPrice:  up,
			LineAmount: la,
		})
	}
	return &domain.Order{
		ID:           row.ID,
		TenantID:     row.TenantID,
		Code:         row.Code,
		Status:       row.Status,
		CreatedBy:    row.CreatedBy,
		DecidedBy:    row.DecidedBy.String,
		RejectReason: row.RejectReason.String,
		TotalAmount:  total,
		Lines:        lines,
		CreatedAt:    row.CreatedAt.UTC(),
		UpdatedAt:    row.UpdatedAt.UTC(),
	}, nil
}
