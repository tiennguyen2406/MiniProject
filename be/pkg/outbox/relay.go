package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"
)

const (
	SchemaOrder = "mini_order"
	SchemaStock = "mini_stock"

	DefaultPollInterval = 500 * time.Millisecond
	DefaultBatchSize    = 100
	PublishTimeout      = 3 * time.Second
)

type relayQueries struct {
	selectUnpublished string
	markPublished     string
}

// Relay polls an outbox table using a BYPASSRLS role and publishes events to NATS JetStream.
type Relay struct {
	pool     *pgxpool.Pool
	js       jetstream.JetStream
	queries  relayQueries
	interval time.Duration
	schema   string
}

// NewRelay constructs an outbox Relay for mini_order or mini_stock.
func NewRelay(
	pool *pgxpool.Pool,
	js jetstream.JetStream,
	schema string,
	interval time.Duration,
) (*Relay, error) {
	if pool == nil {
		return nil, errors.New("outbox relay pool is nil")
	}
	if js == nil {
		return nil, errors.New("outbox relay jetstream is nil")
	}
	queries, err := queriesForSchema(schema)
	if err != nil {
		return nil, err
	}
	if interval <= 0 {
		interval = DefaultPollInterval
	}
	return &Relay{
		pool:     pool,
		js:       js,
		queries:  queries,
		interval: interval,
		schema:   schema,
	}, nil
}

func queriesForSchema(schema string) (relayQueries, error) {
	switch schema {
	case SchemaOrder:
		return relayQueries{
			selectUnpublished: `SELECT id, type, payload FROM mini_order.outbox WHERE published_at IS NULL ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`,
			markPublished:     `UPDATE mini_order.outbox SET published_at = now() WHERE id = ANY($1::uuid[])`,
		}, nil
	case SchemaStock:
		return relayQueries{
			selectUnpublished: `SELECT id, type, payload FROM mini_stock.outbox WHERE published_at IS NULL ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`,
			markPublished:     `UPDATE mini_stock.outbox SET published_at = now() WHERE id = ANY($1::uuid[])`,
		}, nil
	default:
		return relayQueries{}, fmt.Errorf("unsupported outbox schema: %s", schema)
	}
}

// Run polls the outbox table on interval until ctx is cancelled.
func (r *Relay) Run(ctx context.Context) error {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		if _, err := r.ProcessBatch(ctx); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("outbox relay batch failed", "schema", r.schema, "error", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

type outboxRow struct {
	id      uuid.UUID
	subject string
	payload []byte
}

// ProcessBatch locks up to DefaultBatchSize unpublished rows, publishes to JetStream, and marks published_at.
func (r *Relay) ProcessBatch(ctx context.Context) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin relay tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				err = errors.Join(err, fmt.Errorf("rollback relay tx: %w", rbErr))
			}
		}
	}()

	rows, err := r.fetchBatch(ctx, tx)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		if err := tx.Commit(ctx); err != nil {
			return 0, fmt.Errorf("commit empty relay tx: %w", err)
		}
		committed = true
		return 0, nil
	}

	publishedIDs, pubErr := r.publishRows(ctx, rows)
	if len(publishedIDs) > 0 {
		if _, markErr := tx.Exec(ctx, r.queries.markPublished, publishedIDs); markErr != nil {
			return 0, fmt.Errorf("mark outbox published: %w", markErr)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit relay tx: %w", err)
	}
	committed = true

	if pubErr != nil {
		return len(publishedIDs), pubErr
	}
	return len(publishedIDs), nil
}

func (r *Relay) fetchBatch(ctx context.Context, tx pgx.Tx) ([]outboxRow, error) {
	dbRows, err := tx.Query(ctx, r.queries.selectUnpublished, DefaultBatchSize)
	if err != nil {
		return nil, fmt.Errorf("select unpublished outbox: %w", err)
	}
	defer dbRows.Close()

	var out []outboxRow
	for dbRows.Next() {
		var row outboxRow
		if err := dbRows.Scan(&row.id, &row.subject, &row.payload); err != nil {
			return nil, fmt.Errorf("scan outbox row: %w", err)
		}
		out = append(out, row)
	}
	if err := dbRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate outbox rows: %w", err)
	}
	return out, nil
}

func (r *Relay) publishRows(ctx context.Context, rows []outboxRow) ([]uuid.UUID, error) {
	published := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		pubCtx, cancel := context.WithTimeout(ctx, PublishTimeout)
		_, err := r.js.Publish(pubCtx, row.subject, row.payload, jetstream.WithMsgID(row.id.String()))
		cancel()
		if err != nil {
			return published, fmt.Errorf("publish outbox event %s (%s): %w", row.id, row.subject, err)
		}
		published = append(published, row.id)
	}
	return published, nil
}
