package money_test

import (
	"errors"
	"testing"

	"github.com/tiennguyen2406/MiniProject/pkg/money"
)

func TestMoneyParseAndArithmetic(t *testing.T) {
	tests := []struct {
		name    string
		amount  string
		qty     int64
		want    string
		wantErr error
	}{
		{name: "exact vnd", amount: "1250000.00", qty: 2, want: "2500000.00"},
		{name: "integer string", amount: "450000", qty: 3, want: "1350000.00"},
		{name: "decimal precision error", amount: "100.123", qty: 1, wantErr: money.ErrInvalidAmount},
		{name: "overflow NUMERIC(18,2)", amount: "9999999999999999.99", qty: 2, wantErr: money.ErrOverflow},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := money.Parse(tc.amount, money.CurrencyVND)
			if err != nil {
				if tc.wantErr == nil || !errors.Is(err, tc.wantErr) {
					t.Fatalf("Parse error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			got, err := m.MulInt(tc.qty)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("MulInt error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected MulInt error: %v", err)
			}
			if got.String() != tc.want {
				t.Fatalf("got %s, want %s", got.String(), tc.want)
			}
		})
	}
}

func TestMoneyAddAndCurrencyCheck(t *testing.T) {
	a, err := money.Parse("100000.00", "VND")
	if err != nil {
		t.Fatal(err)
	}
	b, err := money.Parse("250000.00", "VND")
	if err != nil {
		t.Fatal(err)
	}
	sum, err := a.Add(b)
	if err != nil {
		t.Fatalf("Add failed: %v", err)
	}
	if sum.String() != "350000.00" {
		t.Fatalf("got %s, want 350000.00", sum.String())
	}

	if _, err := money.Parse("100.00", "USD"); !errors.Is(err, money.ErrInvalidCurrency) {
		t.Fatalf("expected ErrInvalidCurrency, got %v", err)
	}
}
