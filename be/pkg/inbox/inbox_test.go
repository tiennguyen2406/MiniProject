package inbox_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/tiennguyen2406/MiniProject/pkg/inbox"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
)

func TestParseEnvelope(t *testing.T) {
	tenantID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	_, validRaw, err := outbox.NewEnvelope(outbox.EnvelopeInput{
		EventType:     outbox.EventOrderApproved,
		Source:        "order",
		TenantID:      tenantID,
		CorrelationID: "order-1",
		Data: outbox.OrderApprovedData{
			OrderID: "order-1",
			Lines:   []outbox.OrderLineItem{{SKU: "BAN-01", Quantity: 1}},
		},
	})
	if err != nil {
		t.Fatalf("NewEnvelope: %v", err)
	}

	tests := []struct {
		name    string
		raw     []byte
		wantErr error
	}{
		{
			name: "valid publisher envelope",
			raw:  validRaw,
		},
		{
			name:    "malformed json",
			raw:     []byte(`{not-json`),
			wantErr: inbox.ErrBadEventData,
		},
		{
			name:    "missing tenantId",
			raw:     []byte(`{"id":"0192f0c4-7a1e-7c3a-9b1d-4f2e8a6c1d00","type":"mini.ord.order.approved","schemaVersion":1,"data":{"orderId":"1"}}`),
			wantErr: inbox.ErrBadEventData,
		},
		{
			name:    "unsupported schemaVersion",
			raw:     []byte(`{"id":"0192f0c4-7a1e-7c3a-9b1d-4f2e8a6c1d00","type":"mini.ord.order.approved","tenantId":"11111111-1111-1111-1111-111111111111","schemaVersion":99,"data":{"orderId":"1"}}`),
			wantErr: inbox.ErrBadEventData,
		},
		{
			name:    "null data payload",
			raw:     []byte(`{"id":"0192f0c4-7a1e-7c3a-9b1d-4f2e8a6c1d00","type":"mini.ord.order.approved","tenantId":"11111111-1111-1111-1111-111111111111","schemaVersion":1,"data":null}`),
			wantErr: inbox.ErrBadEventData,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env, err := inbox.ParseEnvelope(tc.raw)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got err %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if env.TenantID != tenantID || env.Type != outbox.EventOrderApproved {
				t.Fatalf("unexpected parsed envelope: %+v", env)
			}
		})
	}
}
