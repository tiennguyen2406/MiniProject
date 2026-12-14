package domain

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/tiennguyen2406/MiniProject/pkg/money"
)

const (
	ReservationStatusHeld     = "HELD"
	ReservationStatusReleased = "RELEASED"

	// CapStockAdjust grants permission to adjust stock on_hand quantities.
	CapStockAdjust = "stock.adjust"
)

var (
	// ErrItemNotFound indicates one or more requested SKUs do not exist for the tenant.
	ErrItemNotFound = errors.New("stock item not found")
	// ErrInvalidInput indicates invalid request parameters.
	ErrInvalidInput = errors.New("invalid stock input")
	// ErrPermissionDenied indicates the caller lacks the required stock capability.
	ErrPermissionDenied = errors.New("permission denied")
	// ErrBelowReserved indicates an adjustment would make on_hand less than reserved.
	ErrBelowReserved = errors.New("on_hand cannot be less than reserved")
)

// StockItem represents an inventory SKU owned by a tenant.
type StockItem struct {
	SKU       string
	Name      string
	UnitPrice money.Money
	OnHand    int32
	Reserved  int32
}

// Available returns the quantity currently available to reserve (on_hand - reserved).
func (s StockItem) Available() int32 {
	return s.OnHand - s.Reserved
}

// ValidateAdjustment ensures delta is non-zero and keeps on_hand >= reserved within int32 bounds.
func (s StockItem) ValidateAdjustment(delta int32) error {
	if delta == 0 {
		return fmt.Errorf("%w: mức điều chỉnh tồn kho phải khác 0", ErrInvalidInput)
	}
	next := int64(s.OnHand) + int64(delta)
	if next < int64(s.Reserved) {
		return fmt.Errorf("%w: tồn kho sau điều chỉnh (%d) nhỏ hơn đang giữ (%d)", ErrBelowReserved, next, s.Reserved)
	}
	if next > math.MaxInt32 {
		return fmt.Errorf("%w: tồn kho vượt quá giới hạn tối đa", ErrInvalidInput)
	}
	return nil
}

// ReserveLine describes a requested quantity for a single SKU.
type ReserveLine struct {
	SKU      string
	Quantity int32
}

// CheckAvailability returns a sorted slice of SKUs that are missing or lack sufficient available stock.
func CheckAvailability(items []StockItem, lines []ReserveLine) []string {
	bySKU := make(map[string]StockItem, len(items))
	for _, it := range items {
		bySKU[it.SKU] = it
	}
	var short []string
	for _, line := range lines {
		it, ok := bySKU[line.SKU]
		if !ok || line.Quantity <= 0 || it.Available() < line.Quantity {
			short = append(short, line.SKU)
		}
	}
	sort.Strings(short)
	return short
}
