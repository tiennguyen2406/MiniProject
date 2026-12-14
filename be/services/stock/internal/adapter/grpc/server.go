package grpc

import (
	"context"
	"errors"

	stockv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/stock/v1"
	"github.com/tiennguyen2406/MiniProject/services/stock/internal/domain"
	"github.com/tiennguyen2406/MiniProject/services/stock/internal/usecase"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Server implements mini.stock.v1.StockService.
type Server struct {
	stockv1.UnimplementedStockServiceServer
	uc *usecase.StockUsecase
}

// NewServer constructs a gRPC StockService server.
func NewServer(uc *usecase.StockUsecase) *Server {
	return &Server{uc: uc}
}

// ListItems returns all stock items visible to the caller's tenant.
func (s *Server) ListItems(ctx context.Context, _ *stockv1.ListItemsRequest) (*stockv1.ListItemsResponse, error) {
	items, err := s.uc.ListItems(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	return &stockv1.ListItemsResponse{Items: toProtoItems(items)}, nil
}

// GetItems returns stock items for the requested SKUs.
func (s *Server) GetItems(ctx context.Context, req *stockv1.GetItemsRequest) (*stockv1.GetItemsResponse, error) {
	if req == nil || len(req.GetSkus()) == 0 {
		return nil, statusWithReason(codes.InvalidArgument, "INVALID_ARGUMENT", "danh sách mã hàng không được trống")
	}
	items, err := s.uc.GetItems(ctx, req.GetSkus())
	if err != nil {
		return nil, mapError(err)
	}
	return &stockv1.GetItemsResponse{Items: toProtoItems(items)}, nil
}

// AdjustStock updates on_hand for a SKU without letting on_hand fall below reserved.
func (s *Server) AdjustStock(ctx context.Context, req *stockv1.AdjustStockRequest) (*stockv1.AdjustStockResponse, error) {
	if req == nil || req.GetSku() == "" || req.GetDelta() == 0 {
		return nil, statusWithReason(codes.InvalidArgument, "INVALID_ARGUMENT", "mã hàng và mức điều chỉnh không hợp lệ")
	}
	item, err := s.uc.AdjustStock(ctx, req.GetSku(), req.GetDelta())
	if err != nil {
		return nil, mapError(err)
	}
	return &stockv1.AdjustStockResponse{Item: toProtoItem(item)}, nil
}

func toProtoItems(items []domain.StockItem) []*stockv1.StockItem {
	out := make([]*stockv1.StockItem, 0, len(items))
	for _, it := range items {
		out = append(out, toProtoItem(it))
	}
	return out
}

func toProtoItem(it domain.StockItem) *stockv1.StockItem {
	return &stockv1.StockItem{
		Sku:  it.SKU,
		Name: it.Name,
		UnitPrice: &stockv1.Money{
			Amount:       it.UnitPrice.String(),
			CurrencyCode: it.UnitPrice.CurrencyCode(),
		},
		OnHand:    it.OnHand,
		Reserved:  it.Reserved,
		Available: it.Available(),
	}
}

func mapError(err error) error {
	switch {
	case errors.Is(err, domain.ErrPermissionDenied):
		return statusWithReason(codes.PermissionDenied, "PERMISSION_DENIED", "bạn không có quyền điều chỉnh tồn kho")
	case errors.Is(err, domain.ErrBelowReserved):
		return statusWithReason(codes.FailedPrecondition, "ON_HAND_BELOW_RESERVED", "không thể giảm tồn thực tế nhỏ hơn số lượng đang giữ")
	case errors.Is(err, domain.ErrItemNotFound):
		return statusWithReason(codes.NotFound, "ITEM_NOT_FOUND", "không tìm thấy mặt hàng")
	case errors.Is(err, domain.ErrInvalidInput):
		return statusWithReason(codes.InvalidArgument, "INVALID_ARGUMENT", "dữ liệu đầu vào không hợp lệ")
	default:
		return status.Error(codes.Internal, "lỗi hệ thống kho")
	}
}

func statusWithReason(code codes.Code, reason, msg string) error {
	st := status.New(code, msg)
	detailed, err := st.WithDetails(&errdetails.ErrorInfo{
		Reason: reason,
		Domain: "mini.stock",
	})
	if err != nil {
		return st.Err()
	}
	return detailed.Err()
}
