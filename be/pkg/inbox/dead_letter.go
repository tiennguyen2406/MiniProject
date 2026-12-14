package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
)

// DeadLetterEntry describes a failed message persisted after retries are exhausted.
type DeadLetterEntry struct {
	TenantID uuid.UUID
	Consumer string
	EventID  uuid.UUID
	Subject  string
	Payload  []byte
	ErrorMsg string
	Attempts int32
}

// DeadLetterWriter persists poisoned or repeatedly failing messages into dead_letter.
type DeadLetterWriter interface {
	Write(ctx context.Context, entry DeadLetterEntry) error
}

// PgDeadLetterWriter stores dead-letter entries inside a tenant-isolated PostgreSQL transaction.
type PgDeadLetterWriter struct {
	pool        *pgxpool.Pool
	insertQuery string
}

// NewPgDeadLetterWriter constructs a PgDeadLetterWriter for mini_order or mini_stock.
func NewPgDeadLetterWriter(pool *pgxpool.Pool, schema string) (*PgDeadLetterWriter, error) {
	if pool == nil {
		return nil, errors.New("dead letter pool is nil")
	}
	query, err := insertDeadLetterQuery(schema)
	if err != nil {
		return nil, err
	}
	return &PgDeadLetterWriter{pool: pool, insertQuery: query}, nil
}

func insertDeadLetterQuery(schema string) (string, error) {
	switch schema {
	case outbox.SchemaOrder:
		return `INSERT INTO mini_order.dead_letter (id, tenant_id, consumer, event_id, subject, payload, error_msg, attempts)
		        VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, nil
	case outbox.SchemaStock:
		return `INSERT INTO mini_stock.dead_letter (id, tenant_id, consumer, event_id, subject, payload, error_msg, attempts)
		        VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, nil
	default:
		return "", fmt.Errorf("unsupported dead_letter schema: %s", schema)
	}
}

// Write records entry into <schema>.dead_letter inside a tenant-scoped transaction.
func (w *PgDeadLetterWriter) Write(ctx context.Context, entry DeadLetterEntry) error {
	if entry.TenantID == uuid.Nil {
		return errors.New("dead letter entry missing tenant_id")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("generate dead letter id: %w", err)
	}
	attempts := entry.Attempts
	if attempts <= 0 {
		attempts = 1
	}
	payload := normalizeJSONPayload(entry.Payload)
	writeCtx, cancel := context.WithTimeout(ctx, defaultHandlerTimeout)
	defer cancel()

	tenantCtx := tenant.WithIdentity(writeCtx, tenant.NewIdentity(entry.TenantID, "system", nil))
	return db.InTx(tenantCtx, w.pool, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(
			tenantCtx,
			w.insertQuery,
			id,
			entry.TenantID,
			entry.Consumer,
			entry.EventID,
			entry.Subject,
			payload,
			entry.ErrorMsg,
			attempts,
		)
		if execErr != nil {
			return fmt.Errorf("insert dead_letter row: %w", execErr)
		}
		return nil
	})
}

func normalizeJSONPayload(raw []byte) []byte {
	if len(raw) > 0 && json.Valid(raw) {
		return raw
	}
	wrapped, err := json.Marshal(map[string]string{"raw": string(raw)})
	if err != nil {
		return []byte(`{"raw":""}`)
	}
	return wrapped
}
