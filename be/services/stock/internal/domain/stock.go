package domain

import (
	"errors"
	"sort"

	"github.com/tiennguyen2406/MiniProject/pkg/money"
)

const (
	ReservationStatusHeld     = "HELD"
	ReservationStatusReleased = "RELEASED"
)

var (
	// ErrItemNotFound indicates one or more requested SKUs do not exist for the tenant.
	ErrItemNotFound = errors.New("stock item not found")
	// ErrInvalidInput indicates invalid request parameters.
	ErrInvalidInput = errors.New("invalid stock input")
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
