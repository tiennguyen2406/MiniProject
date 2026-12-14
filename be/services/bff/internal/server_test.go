package internal_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	stockv1 "github.com/tiennguyen2406/MiniProject/gen/go/mini/stock/v1"
	bff "github.com/tiennguyen2406/MiniProject/services/bff/internal"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestBFFAuthAndErrorMapping(t *testing.T) {
	stubStock := &stubStockService{}
	h := bff.NewServer(nil, stubStock, "http://127.0.0.1:3000").Handler()

	t.Run("unknown user returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
		req.Header.Set("X-Dev-User", "stranger")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("got %d, want 401", rec.Code)
		}
	})

	t.Run("valid user returns me and forwards gRPC metadata", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/stock-items", nil)
		req.Header.Set("X-Dev-User", "binh")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
		if stubStock.lastTenant != bff.TenantAID || stubStock.lastUser != "binh" {
			t.Fatalf("unexpected forwarded metadata: tenant=%s user=%s", stubStock.lastTenant, stubStock.lastUser)
		}
	})

	t.Run("gRPC ErrorInfo maps to HTTP status and JSON body", func(t *testing.T) {
		st := status.New(codes.PermissionDenied, "Bạn không thể tự duyệt đơn do mình lập")
		detailed, _ := st.WithDetails(&errdetails.ErrorInfo{Reason: "SELF_APPROVAL"})
		stubStock.err = detailed.Err()

		req := httptest.NewRequest(http.MethodGet, "/api/stock-items", nil)
		req.Header.Set("X-Dev-User", "binh")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("got %d, want 403", rec.Code)
		}
		var body map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["code"] != "SELF_APPROVAL" {
			t.Fatalf("got code %q, want SELF_APPROVAL", body["code"])
		}
	})
}

type stubStockService struct {
	stockv1.StockServiceClient
	lastTenant string
	lastUser   string
	err        error
}

func (s *stubStockService) ListItems(ctx context.Context, _ *stockv1.ListItemsRequest, _ ...grpc.CallOption) (*stockv1.ListItemsResponse, error) {
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		if vals := md.Get("x-tenant-id"); len(vals) > 0 {
			s.lastTenant = vals[0]
		}
		if vals := md.Get("x-user-id"); len(vals) > 0 {
			s.lastUser = vals[0]
		}
	}
	if s.err != nil {
		return nil, s.err
	}
	return &stockv1.ListItemsResponse{
		Items: []*stockv1.StockItem{
			{
				Sku:       "BAN-01",
				Name:      "Bàn làm việc gỗ",
				UnitPrice: &stockv1.Money{Amount: "1250000.00", CurrencyCode: "VND"},
				OnHand:    10,
				Reserved:  0,
				Available: 10,
			},
		},
	}, nil
}
