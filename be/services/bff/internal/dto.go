package internal

import (
	"time"

	orderv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/order/v1"
	stockv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/stock/v1"
)

type moneyDTO struct {
	Amount       string `json:"amount"`
	CurrencyCode string `json:"currencyCode"`
}

type stockItemDTO struct {
	SKU       string   `json:"sku"`
	Name      string   `json:"name"`
	UnitPrice moneyDTO `json:"unitPrice"`
	OnHand    int32    `json:"onHand"`
	Reserved  int32    `json:"reserved"`
	Available int32    `json:"available"`
}

type orderLineDTO struct {
	ID         string   `json:"id"`
	SKU        string   `json:"sku"`
	Quantity   int32    `json:"quantity"`
	UnitPrice  moneyDTO `json:"unitPrice"`
	LineAmount moneyDTO `json:"lineAmount"`
}

type orderDTO struct {
	ID             string         `json:"id"`
	Code           string         `json:"code"`
	Status         string         `json:"status"`
	CreatedBy      string         `json:"createdBy"`
	DecidedBy      string         `json:"decidedBy,omitempty"`
	RejectReason   string         `json:"rejectReason,omitempty"`
	TotalAmount    moneyDTO       `json:"totalAmount"`
	Lines          []orderLineDTO `json:"lines"`
	AllowedActions []string       `json:"allowedActions"`
	CreatedAt      string         `json:"createdAt"`
	UpdatedAt      string         `json:"updatedAt"`
}

func toStockItemDTO(it *stockv1.StockItem) stockItemDTO {
	return stockItemDTO{
		SKU:  it.GetSku(),
		Name: it.GetName(),
		UnitPrice: moneyDTO{
			Amount:       it.GetUnitPrice().GetAmount(),
			CurrencyCode: it.GetUnitPrice().GetCurrencyCode(),
		},
		OnHand:    it.GetOnHand(),
		Reserved:  it.GetReserved(),
		Available: it.GetAvailable(),
	}
}

func toOrderDTO(o *orderv1.Order) orderDTO {
	lines := make([]orderLineDTO, 0, len(o.GetLines()))
	for _, l := range o.GetLines() {
		lines = append(lines, orderLineDTO{
			ID:       l.GetId(),
			SKU:      l.GetSku(),
			Quantity: l.GetQuantity(),
			UnitPrice: moneyDTO{
				Amount:       l.GetUnitPrice().GetAmount(),
				CurrencyCode: l.GetUnitPrice().GetCurrencyCode(),
			},
			LineAmount: moneyDTO{
				Amount:       l.GetLineAmount().GetAmount(),
				CurrencyCode: l.GetLineAmount().GetCurrencyCode(),
			},
		})
	}
	actions := o.GetAllowedActions()
	if actions == nil {
		actions = []string{}
	}
	return orderDTO{
		ID:           o.GetId(),
		Code:         o.GetCode(),
		Status:       statusString(o.GetStatus()),
		CreatedBy:    o.GetCreatedBy(),
		DecidedBy:    o.GetDecidedBy(),
		RejectReason: o.GetRejectReason(),
		TotalAmount: moneyDTO{
			Amount:       o.GetTotalAmount().GetAmount(),
			CurrencyCode: o.GetTotalAmount().GetCurrencyCode(),
		},
		Lines:          lines,
		AllowedActions: actions,
		CreatedAt:      o.GetCreatedAt().AsTime().UTC().Format(time.RFC3339),
		UpdatedAt:      o.GetUpdatedAt().AsTime().UTC().Format(time.RFC3339),
	}
}

func statusString(st orderv1.OrderStatus) string {
	switch st {
	case orderv1.OrderStatus_ORDER_STATUS_PENDING_APPROVAL:
		return "PENDING_APPROVAL"
	case orderv1.OrderStatus_ORDER_STATUS_APPROVED:
		return "APPROVED"
	case orderv1.OrderStatus_ORDER_STATUS_RESERVED:
		return "RESERVED"
	case orderv1.OrderStatus_ORDER_STATUS_OUT_OF_STOCK:
		return "OUT_OF_STOCK"
	case orderv1.OrderStatus_ORDER_STATUS_REJECTED:
		return "REJECTED"
	case orderv1.OrderStatus_ORDER_STATUS_CANCELLED:
		return "CANCELLED"
	default:
		return "UNSPECIFIED"
	}
}
