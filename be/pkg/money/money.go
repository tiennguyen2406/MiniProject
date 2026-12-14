package money

import (
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

const (
	// CurrencyVND is the only currency supported by NEO Mini.
	CurrencyVND = "VND"
)

var (
	// MaxAmount is the maximum magnitude allowed by PostgreSQL NUMERIC(18,2).
	MaxAmount = decimal.RequireFromString("9999999999999999.99")

	// ErrInvalidAmount indicates an unparseable or overly precise monetary amount.
	ErrInvalidAmount = errors.New("invalid monetary amount")
	// ErrInvalidCurrency indicates an unsupported or mismatched currency code.
	ErrInvalidCurrency = errors.New("invalid currency code")
	// ErrOverflow indicates a monetary amount exceeding NUMERIC(18,2).
	ErrOverflow = errors.New("monetary amount overflows NUMERIC(18,2)")
)

// Money represents an exact decimal monetary value paired with a 3-letter currency code.
type Money struct {
	amount       decimal.Decimal
	currencyCode string
}

// Zero returns a zero Money value in the given currency (defaults to VND if empty).
func Zero(currencyCode string) Money {
	if currencyCode == "" {
		currencyCode = CurrencyVND
	}
	return Money{
		amount:       decimal.Zero,
		currencyCode: currencyCode,
	}
}

// Parse parses a decimal string and currency code into a validated Money value.
func Parse(amountStr, currencyCode string) (Money, error) {
	code := strings.ToUpper(strings.TrimSpace(currencyCode))
	if code != CurrencyVND {
		return Money{}, fmt.Errorf("%w: %q", ErrInvalidCurrency, currencyCode)
	}
	trimmed := strings.TrimSpace(amountStr)
	if trimmed == "" {
		return Money{}, fmt.Errorf("%w: empty amount", ErrInvalidAmount)
	}
	d, err := decimal.NewFromString(trimmed)
	if err != nil {
		return Money{}, fmt.Errorf("%w: %v", ErrInvalidAmount, err)
	}
	return FromDecimal(d, code)
}

// FromDecimal constructs Money from a shopspring/decimal.Decimal after validating scale and NUMERIC(18,2) bounds.
func FromDecimal(d decimal.Decimal, currencyCode string) (Money, error) {
	code := strings.ToUpper(strings.TrimSpace(currencyCode))
	if code != CurrencyVND {
		return Money{}, fmt.Errorf("%w: %q", ErrInvalidCurrency, currencyCode)
	}
	// Exponent < -2 means more than 2 fractional digits (e.g. 10.123).
	if d.Exponent() < -2 {
		return Money{}, fmt.Errorf("%w: more than 2 decimal places", ErrInvalidAmount)
	}
	if d.Abs().GreaterThan(MaxAmount) {
		return Money{}, fmt.Errorf("%w: %s", ErrOverflow, d.StringFixed(2))
	}
	return Money{
		amount:       d,
		currencyCode: code,
	}, nil
}

// Decimal returns the underlying exact decimal value.
func (m Money) Decimal() decimal.Decimal {
	return m.amount
}

// CurrencyCode returns the 3-letter currency code.
func (m Money) CurrencyCode() string {
	return m.currencyCode
}

// String formats the amount with exactly 2 decimal places (e.g. "1250000.00").
func (m Money) String() string {
	return m.amount.StringFixed(2)
}

// IsNegative reports whether the amount is strictly less than zero.
func (m Money) IsNegative() bool {
	return m.amount.IsNegative()
}

// Equal reports whether two Money values have identical amount and currency.
func (m Money) Equal(other Money) bool {
	return m.currencyCode == other.currencyCode && m.amount.Equal(other.amount)
}

// Add sums two Money values of the same currency, checking for NUMERIC(18,2) overflow.
func (m Money) Add(other Money) (Money, error) {
	if m.currencyCode != other.currencyCode {
		return Money{}, fmt.Errorf("%w: %s vs %s", ErrInvalidCurrency, m.currencyCode, other.currencyCode)
	}
	return FromDecimal(m.amount.Add(other.amount), m.currencyCode)
}

// MulInt multiplies Money by an integer quantity, checking for NUMERIC(18,2) overflow.
func (m Money) MulInt(qty int64) (Money, error) {
	return FromDecimal(m.amount.Mul(decimal.NewFromInt(qty)), m.currencyCode)
}
