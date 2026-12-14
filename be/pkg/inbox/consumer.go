package inbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
)

const defaultHandlerTimeout = 3 * time.Second

// ConsumerConfig configures a durable JetStream pull consumer.
type ConsumerConfig struct {
	StreamName     string
	DurableName    string
	Subjects       []string
	HandlerTimeout time.Duration
}

// HandlerFunc processes one validated event envelope (must commit DB changes before returning nil).
type HandlerFunc func(ctx context.Context, env outbox.Envelope) error

// RunConsumer ensures the durable consumer exists and processes messages until ctx is cancelled.
func RunConsumer(
	ctx context.Context,
	js jetstream.JetStream,
	cfg ConsumerConfig,
	handler HandlerFunc,
) error {
	if js == nil {
		return errors.New("inbox consumer jetstream is nil")
	}
	if handler == nil {
		return errors.New("inbox consumer handler is nil")
	}
	setupCtx, cancel := context.WithTimeout(ctx, defaultHandlerTimeout)
	defer cancel()

	consumer, err := js.CreateOrUpdateConsumer(setupCtx, cfg.StreamName, jetstream.ConsumerConfig{
		Durable:        cfg.DurableName,
		AckPolicy:      jetstream.AckExplicitPolicy,
		FilterSubjects: cfg.Subjects,
	})
	if err != nil {
		return fmt.Errorf("ensure consumer %s: %w", cfg.DurableName, err)
	}

	timeout := cfg.HandlerTimeout
	if timeout <= 0 {
		timeout = defaultHandlerTimeout
	}

	cc, err := consumer.Consume(func(msg jetstream.Msg) {
		handleMessage(ctx, msg, cfg.DurableName, timeout, handler)
	})
	if err != nil {
		return fmt.Errorf("start consume %s: %w", cfg.DurableName, err)
	}
	defer cc.Stop()

	<-ctx.Done()
	return ctx.Err()
}

func handleMessage(
	ctx context.Context,
	msg jetstream.Msg,
	consumerName string,
	timeout time.Duration,
	handler HandlerFunc,
) {
	env, err := ParseEnvelope(msg.Data())
	if err != nil {
		slog.Error("terminating malformed event", "consumer", consumerName, "subject", msg.Subject(), "error", err)
		if termErr := msg.Term(); termErr != nil {
			slog.Error("failed to terminate malformed message", "consumer", consumerName, "error", termErr)
		}
		return
	}

	hCtx, cancel := context.WithTimeout(ctx, timeout)
	err = handler(hCtx, env)
	cancel()

	if err == nil {
		if ackErr := msg.Ack(); ackErr != nil {
			slog.Error("failed to ack processed event", "consumer", consumerName, "event_id", env.ID, "error", ackErr)
		}
		return
	}
	if errors.Is(err, ErrBadEventData) {
		slog.Error("terminating invalid event payload", "consumer", consumerName, "event_id", env.ID, "error", err)
		if termErr := msg.Term(); termErr != nil {
			slog.Error("failed to terminate invalid event", "consumer", consumerName, "event_id", env.ID, "error", termErr)
		}
		return
	}
	slog.Warn("transient consumer error; skipping ack for redelivery", "consumer", consumerName, "event_id", env.ID, "error", err)
}
