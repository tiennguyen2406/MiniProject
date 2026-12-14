package grpc

import (
	"context"
	"fmt"
	"time"

	stockv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/stock/v1"
	"github.com/tiennguyen2406/MiniProject/pkg/money"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	"github.com/tiennguyen2406/MiniProject/services/order/internal/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const stockCallTimeout = 3 * time.Second

// GRPCStockClient queries StockService over gRPC while propagating tenant metadata.
type GRPCStockClient struct {
	client stockv1.StockServiceClient
}

// NewGRPCStockClient constructs a GRPCStockClient.
func NewGRPCStockClient(client stockv1.StockServiceClient) *GRPCStockClient {
	return &GRPCStockClient{client: client}
}

// GetPrices fetches authoritative unit prices from StockService for the given SKUs.
func (c *GRPCStockClient) GetPrices(ctx context.Context, skus []string) (map[string]money.Money, error) {
	outCtx, err := tenant.ForwardOutgoingContext(ctx)
	if err != nil {
		return nil, err
	}
	callCtx, cancel := context.WithTimeout(outCtx, stockCallTimeout)
	defer cancel()

	resp, err := c.client.GetItems(callCtx, &stockv1.GetItemsRequest{Skus: skus})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, fmt.Errorf("%w: mã hàng không tồn tại trong kho", domain.ErrStockItemNotFound)
		}
		return nil, fmt.Errorf("stock GetItems: %w", err)
	}

	prices := make(map[string]money.Money, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		p, err := money.Parse(it.GetUnitPrice().GetAmount(), it.GetUnitPrice().GetCurrencyCode())
		if err != nil {
			return nil, fmt.Errorf("parse stock price for %s: %w", it.GetSku(), err)
		}
		prices[it.GetSku()] = p
	}
	return prices, nil
}
