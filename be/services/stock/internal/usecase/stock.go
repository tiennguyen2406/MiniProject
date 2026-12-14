package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
	"github.com/tiennguyen2406/MiniProject/pkg/inbox"
	"github.com/tiennguyen2406/MiniProject/pkg/money"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	"github.com/tiennguyen2406/MiniProject/services/stock/internal/adapter/repo"
	"github.com/tiennguyen2406/MiniProject/services/stock/internal/domain"
)

const eventSource = "stock"

// StockUsecase coordinates stock queries and reservations inside tenant-isolated transactions.
type StockUsecase struct {
	pool *pgxpool.Pool
}

// NewStockUsecase creates a new StockUsecase backed by the given connection pool.
func NewStockUsecase(pool *pgxpool.Pool) *StockUsecase {
	return &StockUsecase{pool: pool}
}

// ListItems returns all stock items belonging to the caller's tenant.
func (u *StockUsecase) ListItems(ctx context.Context) ([]domain.StockItem, error) {
	var items []domain.StockItem
	err := db.InTx(ctx, u.pool, func(tx pgx.Tx) error {
		rows, err := repo.New(tx).ListStockItems(ctx)
		if err != nil {
			return fmt.Errorf("list stock items: %w", err)
		}
		items, err = toDomainItems(rows)
		return err
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

// GetItems returns stock items for the requested SKUs and fails with ErrItemNotFound if any SKU is missing.
func (u *StockUsecase) GetItems(ctx context.Context, skus []string) ([]domain.StockItem, error) {
	cleanSKUs := dedupeSKUs(skus)
	if len(cleanSKUs) == 0 {
		return nil, fmt.Errorf("%w: danh sách mã hàng trống", domain.ErrInvalidInput)
	}

	var items []domain.StockItem
	err := db.InTx(ctx, u.pool, func(tx pgx.Tx) error {
		rows, err := repo.New(tx).GetStockItemsBySKUs(ctx, cleanSKUs)
		if err != nil {
			return fmt.Errorf("get stock items by skus: %w", err)
		}
		if len(rows) != len(cleanSKUs) {
			return fmt.Errorf("%w: không tìm thấy đủ mã hàng yêu cầu", domain.ErrItemNotFound)
		}
		items, err = toDomainItems(rows)
		return err
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

// AdjustStock validates stock.adjust capability and updates on_hand without violating on_hand >= reserved.
func (u *StockUsecase) AdjustStock(ctx context.Context, sku string, delta int32) (domain.StockItem, error) {
	id, ok := tenant.FromContext(ctx)
	if !ok || !id.Has(domain.CapStockAdjust) {
		return domain.StockItem{}, fmt.Errorf("%w: thiếu quyền %s", domain.ErrPermissionDenied, domain.CapStockAdjust)
	}
	cleanSKU := strings.TrimSpace(sku)
	if cleanSKU == "" || delta == 0 {
		return domain.StockItem{}, fmt.Errorf("%w: mã hàng hoặc mức điều chỉnh không hợp lệ", domain.ErrInvalidInput)
	}

	var updated domain.StockItem
	err := db.InTx(ctx, u.pool, func(tx pgx.Tx) error {
		q := repo.New(tx)
		lockedRows, err := q.LockStockItemsBySKUs(ctx, []string{cleanSKU})
		if err != nil {
			return fmt.Errorf("lock stock item for adjust: %w", err)
		}
		if len(lockedRows) == 0 {
			return fmt.Errorf("%w: không tìm thấy mặt hàng %s", domain.ErrItemNotFound, cleanSKU)
		}
		items, err := toDomainItems(lockedRows)
		if err != nil {
			return err
		}
		if err := items[0].ValidateAdjustment(delta); err != nil {
			return err
		}
		row, err := q.AdjustStockOnHand(ctx, repo.AdjustStockOnHandParams{
			Sku:    cleanSKU,
			OnHand: delta,
		})
		if err != nil {
			return fmt.Errorf("adjust stock on_hand: %w", err)
		}
		resItems, err := toDomainItems([]repo.MiniStockStockItem{row})
		if err != nil {
			return err
		}
		updated = resItems[0]
		return nil
	})
	if err != nil {
		return domain.StockItem{}, err
	}
	return updated, nil
}

// ReserveForOrder idempotently locks SKUs in sorted order and reserves all lines or none.
func (u *StockUsecase) ReserveForOrder(
	ctx context.Context,
	consumerName string,
	env outbox.Envelope,
) error {
	orderID, lines, err := parseOrderApproved(env)
	if err != nil {
		return err
	}

	tenantCtx := tenant.WithIdentity(ctx, tenant.NewIdentity(env.TenantID, "system", nil))
	return db.InTx(tenantCtx, u.pool, func(tx pgx.Tx) error {
		q := repo.New(tx)
		rowsAffected, err := q.RecordInbox(tenantCtx, repo.RecordInboxParams{
			TenantID: env.TenantID,
			Consumer: consumerName,
			EventID:  env.ID,
		})
		if err != nil {
			return fmt.Errorf("record stock inbox: %w", err)
		}
		if rowsAffected == 0 {
			return nil
		}

		return reserveOrEmitFailure(tenantCtx, q, env, orderID, lines)
	})
}

// ReleaseForOrder idempotently compensates a held reservation when an order is cancelled.
func (u *StockUsecase) ReleaseForOrder(
	ctx context.Context,
	consumerName string,
	env outbox.Envelope,
) error {
	orderID, err := parseOrderCancelled(env)
	if err != nil {
		return err
	}

	tenantCtx := tenant.WithIdentity(ctx, tenant.NewIdentity(env.TenantID, "system", nil))
	return db.InTx(tenantCtx, u.pool, func(tx pgx.Tx) error {
		q := repo.New(tx)
		rowsAffected, err := q.RecordInbox(tenantCtx, repo.RecordInboxParams{
			TenantID: env.TenantID,
			Consumer: consumerName,
			EventID:  env.ID,
		})
		if err != nil {
			return fmt.Errorf("record stock inbox: %w", err)
		}
		if rowsAffected == 0 {
			return nil
		}
		return releaseHeldReservation(tenantCtx, q, orderID)
	})
}

func releaseHeldReservation(ctx context.Context, q *repo.Queries, orderID uuid.UUID) error {
	res, err := q.GetReservationByOrderIDForUpdate(ctx, orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get reservation for release: %w", err)
	}
	if res.Status != domain.ReservationStatusHeld {
		return nil
	}

	lines, err := q.ListReservationLinesByReservationID(ctx, res.ID)
	if err != nil {
		return fmt.Errorf("list reservation lines: %w", err)
	}
	if len(lines) == 0 {
		return q.UpdateReservationStatus(ctx, repo.UpdateReservationStatusParams{
			ID:     res.ID,
			Status: domain.ReservationStatusReleased,
		})
	}

	skus := make([]string, 0, len(lines))
	for _, l := range lines {
		skus = append(skus, l.Sku)
	}
	sort.Strings(skus)
	if _, err := q.LockStockItemsBySKUs(ctx, skus); err != nil {
		return fmt.Errorf("lock stock items for release: %w", err)
	}
	for _, l := range lines {
		if err := q.ReleaseStockReserved(ctx, repo.ReleaseStockReservedParams{
			Sku:      l.Sku,
			Reserved: l.Quantity,
		}); err != nil {
			return fmt.Errorf("release reserved for %s: %w", l.Sku, err)
		}
	}
	return q.UpdateReservationStatus(ctx, repo.UpdateReservationStatusParams{
		ID:     res.ID,
		Status: domain.ReservationStatusReleased,
	})
}

func parseOrderCancelled(env outbox.Envelope) (uuid.UUID, error) {
	var data outbox.OrderCancelledData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return uuid.Nil, fmt.Errorf("%w: decode order.cancelled data: %v", inbox.ErrBadEventData, err)
	}
	orderID, err := uuid.Parse(strings.TrimSpace(data.OrderID))
	if err != nil || orderID == uuid.Nil {
		return uuid.Nil, fmt.Errorf("%w: invalid orderId %q", inbox.ErrBadEventData, data.OrderID)
	}
	return orderID, nil
}

func reserveOrEmitFailure(
	ctx context.Context,
	q *repo.Queries,
	env outbox.Envelope,
	orderID uuid.UUID,
	lines []domain.ReserveLine,
) error {
	skus := sortedLineSKUs(lines)
	lockedRows, err := q.LockStockItemsBySKUs(ctx, skus)
	if err != nil {
		return fmt.Errorf("lock stock items: %w", err)
	}
	items, err := toDomainItems(lockedRows)
	if err != nil {
		return err
	}

	causeID := env.ID.String()
	if shortSKUs := domain.CheckAvailability(items, lines); len(shortSKUs) > 0 {
		return emitStockOutbox(ctx, q, outbox.EnvelopeInput{
			EventType:     outbox.EventReservationFailed,
			Source:        eventSource,
			TenantID:      env.TenantID,
			CorrelationID: orderID.String(),
			CausationID:   &causeID,
			Data:          outbox.ReservationFailedData{OrderID: orderID.String(), ShortSKUs: shortSKUs},
		})
	}

	resID, err := persistReservation(ctx, q, env.TenantID, orderID, lines)
	if err != nil {
		return err
	}
	return emitStockOutbox(ctx, q, outbox.EnvelopeInput{
		EventType:     outbox.EventReservationHeld,
		Source:        eventSource,
		TenantID:      env.TenantID,
		CorrelationID: orderID.String(),
		CausationID:   &causeID,
		Data:          outbox.ReservationHeldData{OrderID: orderID.String(), ReservationID: resID.String()},
	})
}

func persistReservation(
	ctx context.Context,
	q *repo.Queries,
	tenantID uuid.UUID,
	orderID uuid.UUID,
	lines []domain.ReserveLine,
) (uuid.UUID, error) {
	resID, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generate reservation id: %w", err)
	}
	err = q.InsertReservation(ctx, repo.InsertReservationParams{
		ID:        resID,
		TenantID:  tenantID,
		OrderID:   orderID,
		Status:    domain.ReservationStatusHeld,
		CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert reservation: %w", err)
	}
	for _, line := range lines {
		if err := q.AddStockReserved(ctx, repo.AddStockReservedParams{
			Sku:      line.SKU,
			Reserved: line.Quantity,
		}); err != nil {
			return uuid.Nil, fmt.Errorf("add reserved for %s: %w", line.SKU, err)
		}
		if err := q.InsertReservationLine(ctx, repo.InsertReservationLineParams{
			TenantID:      tenantID,
			ReservationID: resID,
			Sku:           line.SKU,
			Quantity:      line.Quantity,
		}); err != nil {
			return uuid.Nil, fmt.Errorf("insert reservation line %s: %w", line.SKU, err)
		}
	}
	return resID, nil
}

func emitStockOutbox(ctx context.Context, q *repo.Queries, in outbox.EnvelopeInput) error {
	env, payload, err := outbox.NewEnvelope(in)
	if err != nil {
		return fmt.Errorf("build stock event %s: %w", in.EventType, err)
	}
	if err := q.InsertOutbox(ctx, repo.InsertOutboxParams{
		ID:        env.ID,
		TenantID:  env.TenantID,
		Type:      env.Type,
		Payload:   payload,
		CreatedAt: env.OccurredAt.UTC(),
	}); err != nil {
		return fmt.Errorf("insert stock outbox %s: %w", in.EventType, err)
	}
	return nil
}

func parseOrderApproved(env outbox.Envelope) (uuid.UUID, []domain.ReserveLine, error) {
	var data outbox.OrderApprovedData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return uuid.Nil, nil, fmt.Errorf("%w: decode order.approved data: %v", inbox.ErrBadEventData, err)
	}
	orderID, err := uuid.Parse(strings.TrimSpace(data.OrderID))
	if err != nil || orderID == uuid.Nil {
		return uuid.Nil, nil, fmt.Errorf("%w: invalid orderId %q", inbox.ErrBadEventData, data.OrderID)
	}
	if len(data.Lines) == 0 {
		return uuid.Nil, nil, fmt.Errorf("%w: empty lines", inbox.ErrBadEventData)
	}
	lines := make([]domain.ReserveLine, 0, len(data.Lines))
	for _, l := range data.Lines {
		sku := strings.TrimSpace(l.SKU)
		if sku == "" || l.Quantity <= 0 {
			return uuid.Nil, nil, fmt.Errorf("%w: invalid line sku=%q qty=%d", inbox.ErrBadEventData, l.SKU, l.Quantity)
		}
		lines = append(lines, domain.ReserveLine{SKU: sku, Quantity: l.Quantity})
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].SKU < lines[j].SKU })
	return orderID, lines, nil
}

func sortedLineSKUs(lines []domain.ReserveLine) []string {
	skus := make([]string, 0, len(lines))
	for _, l := range lines {
		skus = append(skus, l.SKU)
	}
	sort.Strings(skus)
	return skus
}

func dedupeSKUs(skus []string) []string {
	seen := make(map[string]struct{}, len(skus))
	out := make([]string, 0, len(skus))
	for _, s := range skus {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func toDomainItems(rows []repo.MiniStockStockItem) ([]domain.StockItem, error) {
	out := make([]domain.StockItem, 0, len(rows))
	for _, r := range rows {
		price, err := money.FromDecimal(r.UnitPrice, strings.TrimSpace(r.CurrencyCode))
		if err != nil {
			return nil, fmt.Errorf("invalid price in DB for sku %s: %w", r.Sku, err)
		}
		out = append(out, domain.StockItem{
			SKU:       r.Sku,
			Name:      r.Name,
			UnitPrice: price,
			OnHand:    r.OnHand,
			Reserved:  r.Reserved,
		})
	}
	return out, nil
}
