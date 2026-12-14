package usecase

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
	"github.com/tiennguyen2406/MiniProject/pkg/money"
	"github.com/tiennguyen2406/MiniProject/services/stock/internal/adapter/repo"
	"github.com/tiennguyen2406/MiniProject/services/stock/internal/domain"
)

// StockUsecase coordinates stock queries inside tenant-isolated transactions.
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
