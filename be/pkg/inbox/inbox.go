package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
)

// ErrBadEventData marks malformed envelopes, missing fields, or unsupported schema versions.
var ErrBadEventData = errors.New("invalid event data")

// ParseEnvelope decodes and validates a JSON event envelope.
func ParseEnvelope(raw []byte) (outbox.Envelope, error) {
	var env outbox.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return outbox.Envelope{}, fmt.Errorf("%w: decode envelope: %v", ErrBadEventData, err)
	}
	if env.ID == uuid.Nil {
		return outbox.Envelope{}, fmt.Errorf("%w: missing event id", ErrBadEventData)
	}
	if strings.TrimSpace(env.Type) == "" {
		return outbox.Envelope{}, fmt.Errorf("%w: missing event type", ErrBadEventData)
	}
	if env.TenantID == uuid.Nil {
		return outbox.Envelope{}, fmt.Errorf("%w: missing tenantId", ErrBadEventData)
	}
	if env.SchemaVersion != outbox.CurrentSchemaVersion {
		return outbox.Envelope{}, fmt.Errorf("%w: unsupported schemaVersion %d", ErrBadEventData, env.SchemaVersion)
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return outbox.Envelope{}, fmt.Errorf("%w: missing data payload", ErrBadEventData)
	}
	return env, nil
}

// RecordParams identifies an inbox deduplication entry.
type RecordParams struct {
	Schema   string
	TenantID uuid.UUID
	Consumer string
	EventID  uuid.UUID
}

// TryRecord inserts an inbox deduplication row inside tx. It returns false if already processed.
func TryRecord(ctx context.Context, tx pgx.Tx, p RecordParams) (bool, error) {
	query, err := insertInboxQuery(p.Schema)
	if err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, query, p.TenantID, p.Consumer, p.EventID)
	if err != nil {
		return false, fmt.Errorf("insert inbox row: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func insertInboxQuery(schema string) (string, error) {
	switch schema {
	case outbox.SchemaOrder:
		return `INSERT INTO mini_order.inbox (tenant_id, consumer, event_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, nil
	case outbox.SchemaStock:
		return `INSERT INTO mini_stock.inbox (tenant_id, consumer, event_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, nil
	default:
		return "", fmt.Errorf("unsupported inbox schema: %s", schema)
	}
}
