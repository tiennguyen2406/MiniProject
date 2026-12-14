package tenant

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	// HeaderTenantID is the gRPC metadata key carrying the caller tenant UUID.
	HeaderTenantID = "x-tenant-id"
	// HeaderUserID is the gRPC metadata key carrying the caller user identifier.
	HeaderUserID = "x-user-id"
	// HeaderCapabilities is the gRPC metadata key carrying comma-separated capabilities.
	HeaderCapabilities = "x-capabilities"
)

// ErrMissingTenant indicates that tenant identity is absent or invalid in context/metadata.
var ErrMissingTenant = errors.New("missing or invalid tenant identity")

type contextKey struct{}

// Identity represents the authenticated tenant, user, and capability set for a request.
type Identity struct {
	TenantID     uuid.UUID
	UserID       string
	Capabilities map[string]struct{}
}

// NewIdentity constructs an Identity from a tenant UUID, user ID, and capability list.
func NewIdentity(tenantID uuid.UUID, userID string, caps []string) Identity {
	capSet := make(map[string]struct{}, len(caps))
	for _, c := range caps {
		trimmed := strings.TrimSpace(c)
		if trimmed != "" {
			capSet[trimmed] = struct{}{}
		}
	}
	return Identity{
		TenantID:     tenantID,
		UserID:       strings.TrimSpace(userID),
		Capabilities: capSet,
	}
}

// Has reports whether the identity holds the named capability.
func (id Identity) Has(capability string) bool {
	if len(id.Capabilities) == 0 {
		return false
	}
	_, ok := id.Capabilities[capability]
	return ok
}

// CapabilityList returns the identity's capabilities as a slice.
func (id Identity) CapabilityList() []string {
	out := make([]string, 0, len(id.Capabilities))
	for c := range id.Capabilities {
		out = append(out, c)
	}
	return out
}

// WithIdentity attaches tenant Identity to ctx.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, contextKey{}, id)
}

// FromContext extracts tenant Identity from ctx.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(contextKey{}).(Identity)
	if !ok || id.TenantID == uuid.Nil {
		return Identity{}, false
	}
	return id, true
}

// FromIncomingMetadata parses x-tenant-id, x-user-id, and x-capabilities from gRPC incoming metadata.
func FromIncomingMetadata(ctx context.Context) (Identity, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return Identity{}, ErrMissingTenant
	}
	rawTenant := firstMetaValue(md, HeaderTenantID)
	if rawTenant == "" {
		return Identity{}, ErrMissingTenant
	}
	tenantID, err := uuid.Parse(rawTenant)
	if err != nil || tenantID == uuid.Nil {
		return Identity{}, fmt.Errorf("%w: %v", ErrMissingTenant, err)
	}

	userID := firstMetaValue(md, HeaderUserID)
	rawCaps := firstMetaValue(md, HeaderCapabilities)
	var caps []string
	if rawCaps != "" {
		caps = strings.Split(rawCaps, ",")
	}
	return NewIdentity(tenantID, userID, caps), nil
}

// AppendToOutgoingContext attaches Identity headers to outgoing gRPC metadata.
func AppendToOutgoingContext(ctx context.Context, id Identity) context.Context {
	return metadata.AppendToOutgoingContext(
		ctx,
		HeaderTenantID, id.TenantID.String(),
		HeaderUserID, id.UserID,
		HeaderCapabilities, strings.Join(id.CapabilityList(), ","),
	)
}

// ForwardOutgoingContext copies Identity from ctx into outgoing gRPC metadata.
func ForwardOutgoingContext(ctx context.Context) (context.Context, error) {
	id, ok := FromContext(ctx)
	if !ok {
		return ctx, ErrMissingTenant
	}
	return AppendToOutgoingContext(ctx, id), nil
}

// UnaryServerInterceptor enforces x-tenant-id presence and injects Identity into ctx.
func UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		_ *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		id, err := FromIncomingMetadata(ctx)
		if err != nil {
			return nil, status.Error(codes.Unauthenticated, "thiếu hoặc sai danh tính tenant")
		}
		return handler(WithIdentity(ctx, id), req)
	}
}

func firstMetaValue(md metadata.MD, key string) string {
	vals := md.Get(key)
	if len(vals) == 0 {
		return ""
	}
	return strings.TrimSpace(vals[0])
}
