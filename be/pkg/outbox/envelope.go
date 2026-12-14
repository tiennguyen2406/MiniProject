package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go/jetstream"
)

const (
	// StreamName is the shared JetStream stream for all NEO Mini events.
	StreamName = "MINI"
	// StreamSubject captures all mini.<service>.<entity>.<verb> subjects.
	StreamSubject = "mini.>"
	// CurrentSchemaVersion is the active envelope schema version.
	CurrentSchemaVersion = 1

	EventOrderApproved     = "mini.ord.order.approved"
	EventOrderCancelled    = "mini.ord.order.cancelled"
	EventReservationHeld   = "mini.stk.reservation.held"
	EventReservationFailed = "mini.stk.reservation.failed"

	natsOpTimeout = 3 * time.Second
)

// Envelope is the standard JSON event envelope stored in outbox.payload and sent over NATS.
type Envelope struct {
	ID            uuid.UUID       `json:"id"`
	Type          string          `json:"type"`
	Source        string          `json:"source"`
	TenantID      uuid.UUID       `json:"tenantId"`
	CorrelationID string          `json:"correlationId"`
	CausationID   *string         `json:"causationId"`
	OccurredAt    time.Time       `json:"occurredAt"`
	SchemaVersion int             `json:"schemaVersion"`
	Data          json.RawMessage `json:"data"`
}

// OrderLineItem carries SKU and quantity for reservation events (events never carry money).
type OrderLineItem struct {
	SKU      string `json:"sku"`
	Quantity int32  `json:"quantity"`
}

// OrderApprovedData is the payload of mini.ord.order.approved.
type OrderApprovedData struct {
	OrderID string          `json:"orderId"`
	Lines   []OrderLineItem `json:"lines"`
}

// OrderCancelledData is the payload of mini.ord.order.cancelled.
type OrderCancelledData struct {
	OrderID string `json:"orderId"`
}

// ReservationHeldData is the payload of mini.stk.reservation.held.
type ReservationHeldData struct {
	OrderID       string `json:"orderId"`
	ReservationID string `json:"reservationId"`
}

// ReservationFailedData is the payload of mini.stk.reservation.failed.
type ReservationFailedData struct {
	OrderID   string   `json:"orderId"`
	ShortSKUs []string `json:"shortSkus"`
}

// EnvelopeInput carries the parameters needed to build a standard event envelope.
type EnvelopeInput struct {
	EventType     string
	Source        string
	TenantID      uuid.UUID
	CorrelationID string
	CausationID   *string
	Data          any
}

// NewEnvelope builds a UUIDv7 Envelope and marshals it to JSON bytes.
func NewEnvelope(in EnvelopeInput) (Envelope, []byte, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return Envelope{}, nil, fmt.Errorf("generate event id: %w", err)
	}
	rawData, err := json.Marshal(in.Data)
	if err != nil {
		return Envelope{}, nil, fmt.Errorf("marshal event data: %w", err)
	}
	env := Envelope{
		ID:            id,
		Type:          in.EventType,
		Source:        in.Source,
		TenantID:      in.TenantID,
		CorrelationID: in.CorrelationID,
		CausationID:   in.CausationID,
		OccurredAt:    time.Now().UTC(),
		SchemaVersion: CurrentSchemaVersion,
		Data:          rawData,
	}
	payload, err := json.Marshal(env)
	if err != nil {
		return Envelope{}, nil, fmt.Errorf("marshal envelope: %w", err)
	}
	return env, payload, nil
}

// EnsureStream creates or updates the shared MINI JetStream stream covering mini.>.
func EnsureStream(ctx context.Context, js jetstream.JetStream) (jetstream.Stream, error) {
	opCtx, cancel := withDefaultTimeout(ctx, natsOpTimeout)
	defer cancel()

	stream, err := js.CreateOrUpdateStream(opCtx, jetstream.StreamConfig{
		Name:     StreamName,
		Subjects: []string{StreamSubject},
	})
	if err != nil {
		return nil, fmt.Errorf("ensure jetstream stream %s: %w", StreamName, err)
	}
	return stream, nil
}

func withDefaultTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
}
