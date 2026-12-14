package tenant_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestIdentityHas(t *testing.T) {
	id := tenant.NewIdentity(
		uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		"binh",
		[]string{"order.create", " order.approve "},
	)
	if !id.Has("order.create") {
		t.Fatal("expected order.create capability")
	}
	if !id.Has("order.approve") {
		t.Fatal("expected order.approve capability")
	}
	if id.Has("order.delete") {
		t.Fatal("unexpected order.delete capability")
	}
}

func TestUnaryServerInterceptor(t *testing.T) {
	interceptor := tenant.UnaryServerInterceptor()
	tenantID := "11111111-1111-1111-1111-111111111111"

	t.Run("missing x-tenant-id returns UNAUTHENTICATED", func(t *testing.T) {
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "an"))
		_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{}, func(ctx context.Context, req any) (any, error) {
			return "ok", nil
		})
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("got code %v, want UNAUTHENTICATED", status.Code(err))
		}
	})

	t.Run("valid metadata injects identity into context", func(t *testing.T) {
		md := metadata.Pairs(
			tenant.HeaderTenantID, tenantID,
			tenant.HeaderUserID, "binh",
			tenant.HeaderCapabilities, "order.create, order.approve",
		)
		ctx := metadata.NewIncomingContext(context.Background(), md)
		var got tenant.Identity
		_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{}, func(ctx context.Context, req any) (any, error) {
			var ok bool
			got, ok = tenant.FromContext(ctx)
			if !ok {
				t.Fatal("expected identity in context")
			}
			return "ok", nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.TenantID.String() != tenantID || got.UserID != "binh" || !got.Has("order.approve") {
			t.Fatalf("unexpected identity: %+v", got)
		}
	})
}
