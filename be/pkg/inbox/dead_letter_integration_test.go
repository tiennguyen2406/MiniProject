//go:build integration

package inbox_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
	"github.com/tiennguyen2406/MiniProject/pkg/inbox"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
)

var (
	dlTenantA = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	dlTenantB = uuid.MustParse("22222222-2222-2222-2222-222222222222")
)

func TestConsumer_EX05_Retries5TimesThenWritesDeadLetter(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	appPool := setupDeadLetterTestDB(t, ctx)
	streamName, subject := "MINI_DL_"+strings.ToUpper(uuid.NewString()[:8]), "ex05.dl."+uuid.NewString()[:8]
	js, nc := connectTestJetStream(t, ctx, streamName, subject)
	defer nc.Close()

	writer, err := inbox.NewPgDeadLetterWriter(appPool, outbox.SchemaStock)
	if err != nil {
		t.Fatalf("NewPgDeadLetterWriter: %v", err)
	}

	env, payload, err := outbox.NewEnvelope(outbox.EnvelopeInput{
		EventType:     subject,
		Source:        "order",
		TenantID:      dlTenantA,
		CorrelationID: uuid.NewString(),
		Data: outbox.OrderApprovedData{
			OrderID: uuid.NewString(),
			Lines:   []outbox.OrderLineItem{{SKU: "BAN-01", Quantity: 1}},
		},
	})
	if err != nil {
		t.Fatalf("NewEnvelope: %v", err)
	}

	durable := "ex05-dl-" + uuid.NewString()[:8]
	runCtx, stopConsumer := context.WithCancel(ctx)
	defer stopConsumer()

	var calls atomic.Int32
	doneCh := make(chan error, 1)
	go func() {
		doneCh <- inbox.RunConsumer(runCtx, js, inbox.ConsumerConfig{
			StreamName:  streamName,
			DurableName: durable,
			Subjects:    []string{subject},
			MaxDeliver:  inbox.DefaultMaxDeliver,
			NakDelay:    30 * time.Millisecond,
			AckWait:     2 * time.Second,
			DeadLetter:  writer,
		}, func(_ context.Context, _ outbox.Envelope) error {
			calls.Add(1)
			return errors.New("temporary db timeout")
		})
	}()

	time.Sleep(150 * time.Millisecond)
	if _, err := js.Publish(ctx, subject, payload, jetstream.WithMsgID(env.ID.String())); err != nil {
		t.Fatalf("publish event: %v", err)
	}

	dlRow := pollDeadLetterRow(t, ctx, appPool, env.ID)
	time.Sleep(300 * time.Millisecond)
	stopConsumer()
	<-doneCh

	if gotCalls := calls.Load(); gotCalls != inbox.DefaultMaxDeliver {
		t.Fatalf("handler called %d times, want %d", gotCalls, inbox.DefaultMaxDeliver)
	}
	if dlRow.attempts != inbox.DefaultMaxDeliver || dlRow.consumer != durable || !strings.Contains(dlRow.errMsg, "temporary db timeout") {
		t.Fatalf("unexpected dead_letter row: %+v", dlRow)
	}
	if countB := countDeadLetterForTenant(t, ctx, appPool, dlTenantB, env.ID); countB != 0 {
		t.Fatalf("expected 0 dead_letter rows visible to Tenant B via RLS, got %d", countB)
	}
}

type deadLetterResult struct {
	consumer string
	errMsg   string
	attempts int32
}

func pollDeadLetterRow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, eventID uuid.UUID) deadLetterResult {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	tenantACtx := tenant.WithIdentity(ctx, tenant.NewIdentity(dlTenantA, "system", nil))
	for time.Now().Before(deadline) {
		var res deadLetterResult
		err := db.InTx(tenantACtx, pool, func(tx pgx.Tx) error {
			return tx.QueryRow(
				tenantACtx,
				`SELECT consumer, error_msg, attempts FROM mini_stock.dead_letter WHERE event_id = $1`,
				eventID,
			).Scan(&res.consumer, &res.errMsg, &res.attempts)
		})
		if err == nil {
			return res
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("query dead_letter failed: %v", err)
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for dead_letter row for event %s", eventID)
	return deadLetterResult{}
}

func countDeadLetterForTenant(t *testing.T, ctx context.Context, pool *pgxpool.Pool, tid, eventID uuid.UUID) int {
	t.Helper()
	tCtx := tenant.WithIdentity(ctx, tenant.NewIdentity(tid, "dung", nil))
	var cnt int
	err := db.InTx(tCtx, pool, func(tx pgx.Tx) error {
		return tx.QueryRow(tCtx, `SELECT count(*) FROM mini_stock.dead_letter WHERE event_id = $1`, eventID).Scan(&cnt)
	})
	if err != nil {
		t.Fatalf("count dead_letter for tenant %s failed: %v", tid, err)
	}
	return cnt
}

func connectTestJetStream(t *testing.T, ctx context.Context, streamName, subject string) (jetstream.JetStream, *nats.Conn) {
	t.Helper()
	natsURL := envOr("NATS_URL", "nats://127.0.0.1:4222")
	nc, err := nats.Connect(natsURL)
	if err != nil {
		t.Fatalf("connect nats %s: %v", natsURL, err)
	}
	js, err := jetstream.New(nc)
	if err != nil {
		nc.Close()
		t.Fatalf("jetstream new: %v", err)
	}
	if _, err := js.CreateStream(ctx, jetstream.StreamConfig{
		Name:     streamName,
		Subjects: []string{subject},
		Storage:  jetstream.MemoryStorage,
	}); err != nil {
		nc.Close()
		t.Fatalf("create test stream: %v", err)
	}
	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = js.DeleteStream(cleanCtx, streamName)
	})
	return js, nc
}

func setupDeadLetterTestDB(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	beRoot := findBERoot(t)
	loadDotEnv(filepath.Join(beRoot, ".env"))

	host, port := envOr("POSTGRES_HOST", "127.0.0.1"), envOr("POSTGRES_PORT", "5432")
	pgUser, pgPass := envOr("POSTGRES_USER", "postgres"), os.Getenv("POSTGRES_PASSWORD")
	adminDB := envOr("POSTGRES_DB", "neo_mini")
	appUser, appPass := envOr("MINI_APP_USER", "mini_app"), os.Getenv("MINI_APP_PASSWORD")
	if pgPass == "" || appPass == "" {
		t.Fatal("POSTGRES_PASSWORD and MINI_APP_PASSWORD must be set")
	}

	adminPool, err := db.NewPool(ctx, fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", pgUser, pgPass, host, port, adminDB))
	if err != nil {
		t.Fatalf("connect admin postgres: %v", err)
	}
	testDB := "neo_mini_dl_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+testDB+" TEMPLATE template0"); err != nil {
		adminPool.Close()
		t.Fatalf("create test db %s: %v", testDB, err)
	}
	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = adminPool.Exec(cleanCtx, "DROP DATABASE IF EXISTS "+testDB+" WITH (FORCE)")
		adminPool.Close()
	})

	testAdminPool, err := db.NewPool(ctx, fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", pgUser, pgPass, host, port, testDB))
	if err != nil {
		t.Fatalf("connect test admin db: %v", err)
	}
	defer testAdminPool.Close()

	for _, rel := range []string{
		filepath.Join("services", "stock", "migrations", "00001_init_stock.sql"),
		filepath.Join("services", "stock", "migrations", "00004_add_dead_letter.sql"),
	} {
		if _, err := testAdminPool.Exec(ctx, extractGooseUp(t, filepath.Join(beRoot, rel))); err != nil {
			t.Fatalf("apply migration %s: %v", rel, err)
		}
	}

	appPool, err := db.NewPool(ctx, fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", appUser, appPass, host, port, testDB))
	if err != nil {
		t.Fatalf("connect mini_app to test db: %v", err)
	}
	t.Cleanup(appPool.Close)
	return appPool
}

func extractGooseUp(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read migration %s: %v", path, err)
	}
	c := string(raw)
	start := strings.Index(c, "-- +goose Up") + len("-- +goose Up")
	if end := strings.Index(c, "-- +goose Down"); end > start {
		return c[start:end]
	}
	return c[start:]
}

func findBERoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate be/go.mod")
		}
		dir = parent
	}
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && os.Getenv(strings.TrimSpace(k)) == "" {
			_ = os.Setenv(strings.TrimSpace(k), strings.TrimSpace(v))
		}
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
