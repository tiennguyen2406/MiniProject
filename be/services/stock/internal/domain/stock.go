package domain

import (
	"errors"

	"github.com/tiennguyen2406/MiniProject/pkg/money"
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
