package grpc

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	orderv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/order/v1"
	"github.com/tiennguyen2406/MiniProject/services/order/internal/domain"
	"github.com/tiennguyen2406/MiniProject/services/order/internal/usecase"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const headerIdempotencyKey = "x-idempotency-key"

// Server implements mini.order.v1.OrderService.
type Server struct {
	orderv1.UnimplementedOrderServiceServer
	uc *usecase.OrderUsecase
}

// NewServer constructs an OrderService gRPC server.
func NewServer(uc *usecase.OrderUsecase) *Server {
	return &Server{uc: uc}
}

func (s *Server) CreateOrder(ctx context.Context, req *orderv1.CreateOrderRequest) (*orderv1.CreateOrderResponse, error) {
	idemKey, err := parseIdempotencyKey(ctx)
	if err != nil {
		return nil, statusWithReason(codes.InvalidArgument, "MISSING_IDEMPOTENCY_KEY", "thiếu hoặc sai x-idempotency-key")
	}
	inputs := make([]domain.LineInput, 0, len(req.GetLines()))
	for _, l := range req.GetLines() {
		inputs = append(inputs, domain.LineInput{
			SKU:      l.GetSku(),
			Quantity: l.GetQuantity(),
		})
	}
	order, err := s.uc.CreateOrder(ctx, idemKey, inputs)
	if err != nil {
		return nil, mapError(err)
	}
	return &orderv1.CreateOrderResponse{Order: toProtoOrder(order, nil)}, nil
}

func (s *Server) GetOrder(ctx context.Context, req *orderv1.GetOrderRequest) (*orderv1.GetOrderResponse, error) {
	orderID, err := uuid.Parse(strings.TrimSpace(req.GetId()))
	if err != nil {
		return nil, statusWithReason(codes.InvalidArgument, "INVALID_ARGUMENT", "mã đơn hàng không hợp lệ")
	}
	order, actions, err := s.uc.GetOrder(ctx, orderID)
	if err != nil {
		return nil, mapError(err)
	}
	return &orderv1.GetOrderResponse{Order: toProtoOrder(order, actions)}, nil
}

func (s *Server) ListOrders(ctx context.Context, _ *orderv1.ListOrdersRequest) (*orderv1.ListOrdersResponse, error) {
	orders, err := s.uc.ListOrders(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]*orderv1.Order, 0, len(orders))
	for _, o := range orders {
		out = append(out, toProtoOrder(o, nil))
	}
	return &orderv1.ListOrdersResponse{Orders: out}, nil
}

func (s *Server) ApproveOrder(ctx context.Context, req *orderv1.ApproveOrderRequest) (*orderv1.ApproveOrderResponse, error) {
	orderID, err := uuid.Parse(strings.TrimSpace(req.GetId()))
	if err != nil {
		return nil, statusWithReason(codes.InvalidArgument, "INVALID_ARGUMENT", "mã đơn hàng không hợp lệ")
	}
	order, err := s.uc.ApproveOrder(ctx, orderID)
	if err != nil {
		return nil, mapError(err)
	}
	return &orderv1.ApproveOrderResponse{Order: toProtoOrder(order, nil)}, nil
}

func (s *Server) RejectOrder(ctx context.Context, req *orderv1.RejectOrderRequest) (*orderv1.RejectOrderResponse, error) {
	orderID, err := uuid.Parse(strings.TrimSpace(req.GetId()))
	if err != nil {
		return nil, statusWithReason(codes.InvalidArgument, "INVALID_ARGUMENT", "mã đơn hàng không hợp lệ")
	}
	order, err := s.uc.RejectOrder(ctx, orderID, req.GetReason())
	if err != nil {
		return nil, mapError(err)
	}
	return &orderv1.RejectOrderResponse{Order: toProtoOrder(order, nil)}, nil
}

func (s *Server) CancelOrder(ctx context.Context, req *orderv1.CancelOrderRequest) (*orderv1.CancelOrderResponse, error) {
	orderID, err := uuid.Parse(strings.TrimSpace(req.GetId()))
	if err != nil {
		return nil, statusWithReason(codes.InvalidArgument, "INVALID_ARGUMENT", "mã đơn hàng không hợp lệ")
	}
	order, err := s.uc.CancelOrder(ctx, orderID)
	if err != nil {
		return nil, mapError(err)
	}
	return &orderv1.CancelOrderResponse{Order: toProtoOrder(order, nil)}, nil
}

func parseIdempotencyKey(ctx context.Context) (uuid.UUID, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return uuid.Nil, domain.ErrMissingIdempotencyKey
	}
	vals := md.Get(headerIdempotencyKey)
	if len(vals) == 0 {
		return uuid.Nil, domain.ErrMissingIdempotencyKey
	}
	return uuid.Parse(strings.TrimSpace(vals[0]))
}

func toProtoOrder(o *domain.Order, actions []string) *orderv1.Order {
	lines := make([]*orderv1.OrderLine, 0, len(o.Lines))
	for _, l := range o.Lines {
		lines = append(lines, &orderv1.OrderLine{
			Id:       l.ID.String(),
			Sku:      l.SKU,
			Quantity: l.Quantity,
			UnitPrice: &orderv1.Money{
				Amount:       l.UnitPrice.String(),
				CurrencyCode: l.UnitPrice.CurrencyCode(),
			},
			LineAmount: &orderv1.Money{
				Amount:       l.LineAmount.String(),
				CurrencyCode: l.LineAmount.CurrencyCode(),
			},
		})
	}
	return &orderv1.Order{
		Id:           o.ID.String(),
		Code:         o.Code,
		Status:       toProtoStatus(o.Status),
		CreatedBy:    o.CreatedBy,
		DecidedBy:    o.DecidedBy,
		RejectReason: o.RejectReason,
		TotalAmount: &orderv1.Money{
			Amount:       o.TotalAmount.String(),
			CurrencyCode: o.TotalAmount.CurrencyCode(),
		},
		Lines:          lines,
		AllowedActions: actions,
		CreatedAt:      timestamppb.New(o.CreatedAt),
		UpdatedAt:      timestamppb.New(o.UpdatedAt),
	}
}

func toProtoStatus(st string) orderv1.OrderStatus {
	switch st {
	case domain.StatusPendingApproval:
		return orderv1.OrderStatus_ORDER_STATUS_PENDING_APPROVAL
	case domain.StatusApproved:
		return orderv1.OrderStatus_ORDER_STATUS_APPROVED
	case domain.StatusReserved:
		return orderv1.OrderStatus_ORDER_STATUS_RESERVED
	case domain.StatusOutOfStock:
		return orderv1.OrderStatus_ORDER_STATUS_OUT_OF_STOCK
	case domain.StatusRejected:
		return orderv1.OrderStatus_ORDER_STATUS_REJECTED
	case domain.StatusCancelled:
		return orderv1.OrderStatus_ORDER_STATUS_CANCELLED
	default:
		return orderv1.OrderStatus_ORDER_STATUS_UNSPECIFIED
	}
}

func mapError(err error) error {
	switch {
	case errors.Is(err, domain.ErrDuplicateSKU):
		return statusWithReason(codes.InvalidArgument, "DUPLICATE_SKU", "mã hàng bị trùng trong đơn")
	case errors.Is(err, domain.ErrMissingIdempotencyKey):
		return statusWithReason(codes.InvalidArgument, "MISSING_IDEMPOTENCY_KEY", "thiếu Idempotency-Key")
	case errors.Is(err, domain.ErrMoneyOverflow):
		return statusWithReason(codes.InvalidArgument, "MONEY_OVERFLOW", "tổng tiền vượt giới hạn cho phép")
	case errors.Is(err, domain.ErrInvalidInput):
		return statusWithReason(codes.InvalidArgument, "INVALID_ARGUMENT", err.Error())
	case errors.Is(err, domain.ErrStockItemNotFound):
		return statusWithReason(codes.NotFound, "ITEM_NOT_FOUND", "mã hàng không tồn tại")
	case errors.Is(err, domain.ErrNotFound):
		return statusWithReason(codes.NotFound, "ORDER_NOT_FOUND", "không tìm thấy đơn hàng")
	case errors.Is(err, domain.ErrSelfApproval):
		return statusWithReason(codes.PermissionDenied, "SELF_APPROVAL", "Bạn không thể tự duyệt đơn do mình lập")
	case errors.Is(err, domain.ErrForbidden):
		return statusWithReason(codes.PermissionDenied, "PERMISSION_DENIED", "Bạn không có quyền thực hiện thao tác này")
	case errors.Is(err, domain.ErrInvalidTransition):
		return statusWithReason(codes.FailedPrecondition, "INVALID_TRANSITION", "trạng thái đơn hàng không hợp lệ cho thao tác này")
	default:
		return status.Error(codes.Internal, "lỗi hệ thống đơn hàng")
	}
}

func statusWithReason(code codes.Code, reason, msg string) error {
	st := status.New(code, msg)
	detailed, err := st.WithDetails(&errdetails.ErrorInfo{
		Reason: reason,
		Domain: "mini.order",
	})
	if err != nil {
		return st.Err()
	}
	return detailed.Err()
}
