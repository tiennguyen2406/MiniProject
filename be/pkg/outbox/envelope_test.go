package outbox_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
)

func TestEnvelopeJSONFormatAndNoMoney(t *testing.T) {
	tenantID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	orderID := "0192f0c4-7a1e-7c3a-9b1d-4f2e8a6c1d00"

	env, raw, err := outbox.NewEnvelope(outbox.EnvelopeInput{
		EventType:     outbox.EventOrderApproved,
		Source:        "order",
		TenantID:      tenantID,
		CorrelationID: orderID,
		Data: outbox.OrderApprovedData{
			OrderID: orderID,
			Lines:   []outbox.OrderLineItem{{SKU: "BAN-01", Quantity: 2}},
		},
	})
	if err != nil {
		t.Fatalf("NewEnvelope failed: %v", err)
	}
	if env.ID.Version() != 7 {
		t.Fatalf("got UUID version %d, want 7", env.ID.Version())
	}
	if env.OccurredAt.Location() != time.UTC {
		t.Fatalf("expected UTC OccurredAt, got %v", env.OccurredAt.Location())
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal raw JSON: %v", err)
	}

	requiredKeys := []string{
		"id", "type", "source", "tenantId", "correlationId",
		"causationId", "occurredAt", "schemaVersion", "data",
	}
	for _, k := range requiredKeys {
		if _, ok := decoded[k]; !ok {
			t.Fatalf("missing required JSON key %q in %s", k, string(raw))
		}
	}
	if decoded["causationId"] != nil {
		t.Fatalf("expected causationId=null, got %v", decoded["causationId"])
	}

	rawLower := strings.ToLower(string(raw))
	for _, forbidden := range []string{"unitprice", "totalamount", "lineamount", "currencycode"} {
		if strings.Contains(rawLower, forbidden) {
			t.Fatalf("event payload must not carry money field %q: %s", forbidden, string(raw))
		}
	}
}

func TestEnvelopePublisherConsumerContract(t *testing.T) {
	tenantID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	orderID := "0192f0c4-7a1e-7c3a-9b1d-4f2e8a6c1d00"
	cause := "0192f0c4-7a1e-7c3a-9b1d-4f2e8a6c1d01"

	t.Run("order.approved", func(t *testing.T) {
		pubData := outbox.OrderApprovedData{
			OrderID: orderID,
			Lines: []outbox.OrderLineItem{
				{SKU: "BAN-01", Quantity: 2},
				{SKU: "DEN-01", Quantity: 1},
			},
		}
		_, raw, err := outbox.NewEnvelope(outbox.EnvelopeInput{
			EventType:     outbox.EventOrderApproved,
			Source:        "order",
			TenantID:      tenantID,
			CorrelationID: orderID,
			Data:          pubData,
		})
		if err != nil {
			t.Fatal(err)
		}
		var env outbox.Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		var got outbox.OrderApprovedData
		if err := json.Unmarshal(env.Data, &got); err != nil {
			t.Fatal(err)
		}
		if got.OrderID != orderID || len(got.Lines) != 2 || got.Lines[0].SKU != "BAN-01" || got.Lines[0].Quantity != 2 {
			t.Fatalf("consumer parsed unexpected order.approved data: %+v", got)
		}
	})

	t.Run("reservation.held", func(t *testing.T) {
		resID := "0192f0c4-7a1e-7c3a-9b1d-4f2e8a6c1d99"
		_, raw, err := outbox.NewEnvelope(outbox.EnvelopeInput{
			EventType:     outbox.EventReservationHeld,
			Source:        "stock",
			TenantID:      tenantID,
			CorrelationID: orderID,
			CausationID:   &cause,
			Data:          outbox.ReservationHeldData{OrderID: orderID, ReservationID: resID},
		})
		if err != nil {
			t.Fatal(err)
		}
		var env outbox.Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		if env.CausationID == nil || *env.CausationID != cause {
			t.Fatalf("got causationId %v, want %s", env.CausationID, cause)
		}
		var got outbox.ReservationHeldData
		if err := json.Unmarshal(env.Data, &got); err != nil {
			t.Fatal(err)
		}
		if got.OrderID != orderID || got.ReservationID != resID {
			t.Fatalf("consumer parsed unexpected reservation.held data: %+v", got)
		}
	})

	t.Run("reservation.failed", func(t *testing.T) {
		_, raw, err := outbox.NewEnvelope(outbox.EnvelopeInput{
			EventType:     outbox.EventReservationFailed,
			Source:        "stock",
			TenantID:      tenantID,
			CorrelationID: orderID,
			CausationID:   &cause,
			Data:          outbox.ReservationFailedData{OrderID: orderID, ShortSKUs: []string{"DEN-01"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		var env outbox.Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		var got outbox.ReservationFailedData
		if err := json.Unmarshal(env.Data, &got); err != nil {
			t.Fatal(err)
		}
		if got.OrderID != orderID || len(got.ShortSKUs) != 1 || got.ShortSKUs[0] != "DEN-01" {
			t.Fatalf("consumer parsed unexpected reservation.failed data: %+v", got)
		}
	})

	t.Run("order.cancelled", func(t *testing.T) {
		_, raw, err := outbox.NewEnvelope(outbox.EnvelopeInput{
			EventType:     outbox.EventOrderCancelled,
			Source:        "order",
			TenantID:      tenantID,
			CorrelationID: orderID,
			Data:          outbox.OrderCancelledData{OrderID: orderID},
		})
		if err != nil {
			t.Fatal(err)
		}
		var env outbox.Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		var got outbox.OrderCancelledData
		if err := json.Unmarshal(env.Data, &got); err != nil {
			t.Fatal(err)
		}
		if got.OrderID != orderID {
			t.Fatalf("consumer parsed unexpected order.cancelled data: %+v", got)
		}
	})
}

func TestNewRelayValidation(t *testing.T) {
	if _, err := outbox.NewRelay(nil, nil, outbox.SchemaOrder, 0); err == nil {
		t.Fatal("expected error for nil pool/jetstream")
	}
}
