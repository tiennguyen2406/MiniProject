package domain_test

import (
	"errors"
	"math"
	"testing"

	"github.com/tiennguyen2406/MiniProject/services/stock/internal/domain"
)

func TestStockItem_ValidateAdjustment_EX03(t *testing.T) {
	item := domain.StockItem{
		SKU:      "BAN-01",
		OnHand:   10,
		Reserved: 4,
	}

	tests := []struct {
		name    string
		delta   int32
		wantErr error
	}{
		{name: "zero delta rejected", delta: 0, wantErr: domain.ErrInvalidInput},
		{name: "decrease making on_hand < reserved rejected", delta: -7, wantErr: domain.ErrBelowReserved},
		{name: "decrease to exact reserved allowed", delta: -6, wantErr: nil},
		{name: "positive increase allowed", delta: 5, wantErr: nil},
		{name: "int32 overflow rejected", delta: math.MaxInt32, wantErr: domain.ErrInvalidInput},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := item.ValidateAdjustment(tc.delta)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateAdjustment(%d) err = %v, want %v", tc.delta, err, tc.wantErr)
			}
		})
	}
}
