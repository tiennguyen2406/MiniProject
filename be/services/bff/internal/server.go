package internal

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	orderv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/order/v1"
	stockv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/stock/v1"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const grpcCallTimeout = 3 * time.Second

// Server exposes REST/JSON endpoints and proxies calls to OrderService and StockService via gRPC.
type Server struct {
	orderClient   orderv1.OrderServiceClient
	stockClient   stockv1.StockServiceClient
	allowedOrigin string
}

// NewServer constructs a BFF HTTP handler.
func NewServer(orderClient orderv1.OrderServiceClient, stockClient stockv1.StockServiceClient, allowedOrigin string) *Server {
	return &Server{
		orderClient:   orderClient,
		stockClient:   stockClient,
		allowedOrigin: allowedOrigin,
	}
}

// Handler returns the configured HTTP mux with CORS and auth handling.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/me", s.withAuth(s.handleMe))
	mux.HandleFunc("GET /api/stock-items", s.withAuth(s.handleListStockItems))
	mux.HandleFunc("POST /api/stock-items/{sku}/adjust", s.withAuth(s.handleAdjustStock))
	mux.HandleFunc("GET /api/orders", s.withAuth(s.handleListOrders))
	mux.HandleFunc("POST /api/orders", s.withAuth(s.handleCreateOrder))
	mux.HandleFunc("GET /api/orders/{id}", s.withAuth(s.handleGetOrder))
	mux.HandleFunc("POST /api/orders/{id}/approve", s.withAuth(s.handleApproveOrder))
	mux.HandleFunc("POST /api/orders/{id}/reject", s.withAuth(s.handleRejectOrder))
	mux.HandleFunc("POST /api/orders/{id}/cancel", s.withAuth(s.handleCancelOrder))
	return s.withCORS(mux)
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (s.allowedOrigin == "*" || origin == s.allowedOrigin || origin == "http://localhost:3000" || origin == "http://127.0.0.1:3000") {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Dev-User, Idempotency-Key")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type authedHandler func(w http.ResponseWriter, r *http.Request, user DevUser)

func (s *Server) withAuth(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawUser := strings.TrimSpace(r.Header.Get("X-Dev-User"))
		user, ok := LookupDevUser(rawUser)
		if !ok {
			writeErrorJSON(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Người dùng không hợp lệ hoặc chưa đăng nhập")
			return
		}
		next(w, r, user)
	}
}

func (s *Server) handleMe(w http.ResponseWriter, _ *http.Request, user DevUser) {
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleListStockItems(w http.ResponseWriter, r *http.Request, user DevUser) {
	ctx, cancel := grpcContext(r.Context(), user, "")
	defer cancel()

	resp, err := s.stockClient.ListItems(ctx, &stockv1.ListItemsRequest{})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	items := make([]stockItemDTO, 0, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		items = append(items, toStockItemDTO(it))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type adjustStockBody struct {
	Delta int32 `json:"delta"`
}

func (s *Server) handleAdjustStock(w http.ResponseWriter, r *http.Request, user DevUser) {
	var body adjustStockBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Dữ liệu JSON không hợp lệ")
		return
	}
	ctx, cancel := grpcContext(r.Context(), user, "")
	defer cancel()

	resp, err := s.stockClient.AdjustStock(ctx, &stockv1.AdjustStockRequest{
		Sku:   r.PathValue("sku"),
		Delta: body.Delta,
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": toStockItemDTO(resp.GetItem())})
}

func (s *Server) handleListOrders(w http.ResponseWriter, r *http.Request, user DevUser) {
	ctx, cancel := grpcContext(r.Context(), user, "")
	defer cancel()

	resp, err := s.orderClient.ListOrders(ctx, &orderv1.ListOrdersRequest{})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	orders := make([]orderDTO, 0, len(resp.GetOrders()))
	for _, o := range resp.GetOrders() {
		orders = append(orders, toOrderDTO(o))
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": orders})
}

type createOrderBody struct {
	Lines []struct {
		SKU      string `json:"sku"`
		Quantity int32  `json:"quantity"`
	} `json:"lines"`
}

func (s *Server) handleCreateOrder(w http.ResponseWriter, r *http.Request, user DevUser) {
	var body createOrderBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Dữ liệu JSON không hợp lệ")
		return
	}
	lines := make([]*orderv1.CreateOrderLineInput, 0, len(body.Lines))
	for _, l := range body.Lines {
		lines = append(lines, &orderv1.CreateOrderLineInput{Sku: l.SKU, Quantity: l.Quantity})
	}

	ctx, cancel := grpcContext(r.Context(), user, r.Header.Get("Idempotency-Key"))
	defer cancel()

	resp, err := s.orderClient.CreateOrder(ctx, &orderv1.CreateOrderRequest{Lines: lines})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"order": toOrderDTO(resp.GetOrder())})
}

func (s *Server) handleGetOrder(w http.ResponseWriter, r *http.Request, user DevUser) {
	ctx, cancel := grpcContext(r.Context(), user, "")
	defer cancel()

	resp, err := s.orderClient.GetOrder(ctx, &orderv1.GetOrderRequest{Id: r.PathValue("id")})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": toOrderDTO(resp.GetOrder())})
}

func (s *Server) handleApproveOrder(w http.ResponseWriter, r *http.Request, user DevUser) {
	ctx, cancel := grpcContext(r.Context(), user, "")
	defer cancel()

	resp, err := s.orderClient.ApproveOrder(ctx, &orderv1.ApproveOrderRequest{Id: r.PathValue("id")})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": toOrderDTO(resp.GetOrder())})
}

type rejectOrderBody struct {
	Reason string `json:"reason"`
}

func (s *Server) handleRejectOrder(w http.ResponseWriter, r *http.Request, user DevUser) {
	var body rejectOrderBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Dữ liệu JSON không hợp lệ")
		return
	}
	ctx, cancel := grpcContext(r.Context(), user, "")
	defer cancel()

	resp, err := s.orderClient.RejectOrder(ctx, &orderv1.RejectOrderRequest{
		Id:     r.PathValue("id"),
		Reason: body.Reason,
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": toOrderDTO(resp.GetOrder())})
}

func (s *Server) handleCancelOrder(w http.ResponseWriter, r *http.Request, user DevUser) {
	ctx, cancel := grpcContext(r.Context(), user, "")
	defer cancel()

	resp, err := s.orderClient.CancelOrder(ctx, &orderv1.CancelOrderRequest{Id: r.PathValue("id")})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": toOrderDTO(resp.GetOrder())})
}

func grpcContext(parent context.Context, user DevUser, idempotencyKey string) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(parent, grpcCallTimeout)
	pairs := []string{
		tenant.HeaderTenantID, user.TenantID,
		tenant.HeaderUserID, user.UserID,
		tenant.HeaderCapabilities, strings.Join(user.Capabilities, ","),
	}
	if strings.TrimSpace(idempotencyKey) != "" {
		pairs = append(pairs, "x-idempotency-key", strings.TrimSpace(idempotencyKey))
	}
	return metadata.AppendToOutgoingContext(ctx, pairs...), cancel
}

func writeGRPCError(w http.ResponseWriter, err error) {
	st, ok := status.FromError(err)
	if !ok {
		writeErrorJSON(w, http.StatusInternalServerError, "INTERNAL", "Lỗi hệ thống, vui lòng thử lại")
		return
	}
	httpCode := mapGRPCCodeToHTTP(st.Code())
	if httpCode == http.StatusInternalServerError {
		writeErrorJSON(w, http.StatusInternalServerError, "INTERNAL", "Dịch vụ tạm thời không khả dụng")
		return
	}
	reason := st.Code().String()
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetReason() != "" {
			reason = info.GetReason()
			break
		}
	}
	writeErrorJSON(w, httpCode, reason, st.Message())
}

func mapGRPCCodeToHTTP(code codes.Code) int {
	switch code {
	case codes.InvalidArgument:
		return http.StatusBadRequest
	case codes.Unauthenticated:
		return http.StatusUnauthorized
	case codes.PermissionDenied:
		return http.StatusForbidden
	case codes.NotFound:
		return http.StatusNotFound
	case codes.FailedPrecondition:
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func writeJSON(w http.ResponseWriter, statusCode int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("encode JSON response failed", "error", err)
	}
}

func writeErrorJSON(w http.ResponseWriter, statusCode int, code, message string) {
	writeJSON(w, statusCode, map[string]string{
		"code":    code,
		"message": message,
	})
}
