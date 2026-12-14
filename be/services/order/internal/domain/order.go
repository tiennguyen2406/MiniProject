package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/tiennguyen2406/MiniProject/pkg/money"
)

const (
	StatusPendingApproval = "PENDING_APPROVAL"
	StatusApproved        = "APPROVED"
	StatusReserved        = "RESERVED"
	StatusOutOfStock      = "OUT_OF_STOCK"
	StatusRejected        = "REJECTED"
	StatusCancelled       = "CANCELLED"

	ActionApprove = "APPROVE"
	ActionReject  = "REJECT"
	ActionCancel  = "CANCEL"

	MinLinesPerOrder = 1
	MaxLinesPerOrder = 20
	MinLineQuantity  = 1
	MaxLineQuantity  = 10000
	MinRejectRunes   = 10
	MaxRejectRunes   = 500
)

var (
	ErrInvalidInput          = errors.New("invalid order input")
	ErrDuplicateSKU          = errors.New("duplicate sku in order")
	ErrInvalidTransition     = errors.New("invalid order status transition")
	ErrSelfApproval          = errors.New("creator cannot approve or reject own order")
	ErrForbidden             = errors.New("missing required capability")
	ErrNotFound              = errors.New("order not found")
	ErrMissingIdempotencyKey = errors.New("missing idempotency key")
	ErrIdempotencyConflict   = errors.New("idempotency key already claimed concurrently")
	ErrStockItemNotFound     = errors.New("stock item not found")
	ErrMoneyOverflow         = errors.New("order monetary total overflows NUMERIC(18,2)")
)

// LineInput represents a requested SKU and quantity from the caller (never includes unit price).
type LineInput struct {
	SKU      string
	Quantity int32
}

// OrderLine represents a persisted order line priced from StockService.
type OrderLine struct {
	ID         uuid.UUID
	SKU        string
	Quantity   int32
	UnitPrice  money.Money
	LineAmount money.Money
}

// AuditEntry records an immutable state transition decision on an order.
type AuditEntry struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	OrderID    uuid.UUID
	Actor      string
	Action     string
	FromStatus string
	ToStatus   string
	Reason     string
	CreatedAt  time.Time
}

// Order represents a sales order aggregate.
type Order struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	Code         string
	Status       string
	CreatedBy    string
	DecidedBy    string
	RejectReason string
	TotalAmount  money.Money
	Lines        []OrderLine
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// ValidateLineInputs checks line count (1..20), quantity bounds (1..10000), and SKU uniqueness.
func ValidateLineInputs(inputs []LineInput) ([]LineInput, error) {
	if len(inputs) < MinLinesPerOrder || len(inputs) > MaxLinesPerOrder {
		return nil, fmt.Errorf("%w: đơn hàng phải có từ %d đến %d dòng", ErrInvalidInput, MinLinesPerOrder, MaxLinesPerOrder)
	}
	seen := make(map[string]struct{}, len(inputs))
	clean := make([]LineInput, 0, len(inputs))
	for _, in := range inputs {
		sku := strings.TrimSpace(in.SKU)
		if sku == "" {
			return nil, fmt.Errorf("%w: mã hàng không được trống", ErrInvalidInput)
		}
		if in.Quantity < MinLineQuantity || in.Quantity > MaxLineQuantity {
			return nil, fmt.Errorf("%w: số lượng của %s phải từ %d đến %d", ErrInvalidInput, sku, MinLineQuantity, MaxLineQuantity)
		}
		if _, dup := seen[sku]; dup {
			return nil, fmt.Errorf("%w: mã hàng %s bị trùng trong đơn", ErrDuplicateSKU, sku)
		}
		seen[sku] = struct{}{}
		clean = append(clean, LineInput{SKU: sku, Quantity: in.Quantity})
	}
	return clean, nil
}

// NewOrderParams holds all inputs required to construct a new Order.
type NewOrderParams struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	Code      string
	CreatedBy string
	Inputs    []LineInput
	Prices    map[string]money.Money
	Now       time.Time
}

// NewOrder builds a PENDING_APPROVAL order and computes exact line and total amounts from stock prices.
func NewOrder(p NewOrderParams) (*Order, error) {
	cleanInputs, err := ValidateLineInputs(p.Inputs)
	if err != nil {
		return nil, err
	}
	lines, total, err := buildPricedLines(cleanInputs, p.Prices)
	if err != nil {
		return nil, err
	}
	utcNow := p.Now.UTC()
	return &Order{
		ID:          p.ID,
		TenantID:    p.TenantID,
		Code:        p.Code,
		Status:      StatusPendingApproval,
		CreatedBy:   p.CreatedBy,
		TotalAmount: total,
		Lines:       lines,
		CreatedAt:   utcNow,
		UpdatedAt:   utcNow,
	}, nil
}

func buildPricedLines(inputs []LineInput, prices map[string]money.Money) ([]OrderLine, money.Money, error) {
	lines := make([]OrderLine, 0, len(inputs))
	total := money.Zero(money.CurrencyVND)
	for _, in := range inputs {
		unitPrice, ok := prices[in.SKU]
		if !ok {
			return nil, money.Money{}, fmt.Errorf("%w: thiếu đơn giá cho mã %s", ErrInvalidInput, in.SKU)
		}
		lineAmt, err := unitPrice.MulInt(int64(in.Quantity))
		if err != nil {
			if errors.Is(err, money.ErrOverflow) {
				return nil, money.Money{}, fmt.Errorf("%w: %v", ErrMoneyOverflow, err)
			}
			return nil, money.Money{}, err
		}
		total, err = total.Add(lineAmt)
		if err != nil {
			if errors.Is(err, money.ErrOverflow) {
				return nil, money.Money{}, fmt.Errorf("%w: %v", ErrMoneyOverflow, err)
			}
			return nil, money.Money{}, err
		}
		lineID, err := uuid.NewV7()
		if err != nil {
			return nil, money.Money{}, fmt.Errorf("generate order line id: %w", err)
		}
		lines = append(lines, OrderLine{
			ID:         lineID,
			SKU:        in.SKU,
			Quantity:   in.Quantity,
			UnitPrice:  unitPrice,
			LineAmount: lineAmt,
		})
	}
	return lines, total, nil
}

// Approve transitions the order from PENDING_APPROVAL to APPROVED.
func (o *Order) Approve(actorUserID string, now time.Time) error {
	if o.Status != StatusPendingApproval {
		return fmt.Errorf("%w: không thể duyệt đơn ở trạng thái %s", ErrInvalidTransition, o.Status)
	}
	o.Status = StatusApproved
	o.DecidedBy = actorUserID
	o.UpdatedAt = now.UTC()
	return nil
}

// Reject transitions the order from PENDING_APPROVAL to REJECTED after validating Unicode rune length.
func (o *Order) Reject(actorUserID, reason string, now time.Time) error {
	if o.Status != StatusPendingApproval {
		return fmt.Errorf("%w: không thể từ chối đơn ở trạng thái %s", ErrInvalidTransition, o.Status)
	}
	trimmed := strings.TrimSpace(reason)
	runeCount := utf8.RuneCountInString(trimmed)
	if runeCount < MinRejectRunes || runeCount > MaxRejectRunes {
		return fmt.Errorf("%w: lý do từ chối phải dài từ %d đến %d ký tự", ErrInvalidInput, MinRejectRunes, MaxRejectRunes)
	}
	o.Status = StatusRejected
	o.DecidedBy = actorUserID
	o.RejectReason = trimmed
	o.UpdatedAt = now.UTC()
	return nil
}

// MarkReserved transitions the order from APPROVED to RESERVED.
func (o *Order) MarkReserved(now time.Time) error {
	if o.Status != StatusApproved {
		return fmt.Errorf("%w: không thể chuyển RESERVED từ %s", ErrInvalidTransition, o.Status)
	}
	o.Status = StatusReserved
	o.UpdatedAt = now.UTC()
	return nil
}

// MarkOutOfStock transitions the order from APPROVED to OUT_OF_STOCK.
func (o *Order) MarkOutOfStock(now time.Time) error {
	if o.Status != StatusApproved {
		return fmt.Errorf("%w: không thể chuyển OUT_OF_STOCK từ %s", ErrInvalidTransition, o.Status)
	}
	o.Status = StatusOutOfStock
	o.UpdatedAt = now.UTC()
	return nil
}

// Cancel transitions a RESERVED order to CANCELLED so stock reservation can be compensated.
func (o *Order) Cancel(now time.Time) error {
	if o.Status != StatusReserved {
		return fmt.Errorf("%w: chỉ có thể hủy đơn đã giữ hàng (trạng thái hiện tại: %s)", ErrInvalidTransition, o.Status)
	}
	o.Status = StatusCancelled
	o.UpdatedAt = now.UTC()
	return nil
}

// AllowedActions computes actions the caller is permitted to take on this order.
func (o *Order) AllowedActions(hasApproveCap bool, callerUserID string) []string {
	if o.Status == StatusPendingApproval && hasApproveCap && o.CreatedBy != callerUserID {
		return []string{ActionApprove, ActionReject}
	}
	if o.Status == StatusReserved && hasApproveCap {
		return []string{ActionCancel}
	}
	return []string{}
}
