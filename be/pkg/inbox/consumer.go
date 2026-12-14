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

const (
	defaultHandlerTimeout = 3 * time.Second
	DefaultMaxDeliver     = 5
	DefaultNakDelay       = 200 * time.Millisecond
	DefaultAckWait        = 5 * time.Second
)

// ConsumerConfig configures a durable JetStream pull consumer.
type ConsumerConfig struct {
	StreamName     string
	DurableName    string
	Subjects       []string
	HandlerTimeout time.Duration
	MaxDeliver     int
	AckWait        time.Duration
	NakDelay       time.Duration
	DeadLetter     DeadLetterWriter
}

type consumerRuntime struct {
	name       string
	timeout    time.Duration
	maxDeliver int
	nakDelay   time.Duration
	deadLetter DeadLetterWriter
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
	rt := resolveRuntime(cfg)
	setupCtx, cancel := context.WithTimeout(ctx, defaultHandlerTimeout)
	defer cancel()

	consumer, err := js.CreateOrUpdateConsumer(setupCtx, cfg.StreamName, jetstream.ConsumerConfig{
		Durable:        cfg.DurableName,
		AckPolicy:      jetstream.AckExplicitPolicy,
		FilterSubjects: cfg.Subjects,
		MaxDeliver:     rt.maxDeliver,
		AckWait:        ackWaitOrDefault(cfg.AckWait),
	})
	if err != nil {
		return fmt.Errorf("ensure consumer %s: %w", cfg.DurableName, err)
	}

	cc, err := consumer.Consume(func(msg jetstream.Msg) {
		handleMessage(ctx, msg, rt, handler)
	})
	if err != nil {
		return fmt.Errorf("start consume %s: %w", cfg.DurableName, err)
	}
	defer cc.Stop()

	<-ctx.Done()
	return ctx.Err()
}

func resolveRuntime(cfg ConsumerConfig) consumerRuntime {
	timeout := cfg.HandlerTimeout
	if timeout <= 0 {
		timeout = defaultHandlerTimeout
	}
	maxDeliver := cfg.MaxDeliver
	if maxDeliver <= 0 {
		maxDeliver = DefaultMaxDeliver
	}
	nakDelay := cfg.NakDelay
	if nakDelay <= 0 {
		nakDelay = DefaultNakDelay
	}
	return consumerRuntime{
		name:       cfg.DurableName,
		timeout:    timeout,
		maxDeliver: maxDeliver,
		nakDelay:   nakDelay,
		deadLetter: cfg.DeadLetter,
	}
}

func ackWaitOrDefault(v time.Duration) time.Duration {
	if v <= 0 {
		return DefaultAckWait
	}
	return v
}

func handleMessage(
	ctx context.Context,
	msg jetstream.Msg,
	rt consumerRuntime,
	handler HandlerFunc,
) {
	env, err := ParseEnvelope(msg.Data())
	if err != nil {
		slog.Error("terminating malformed event", "consumer", rt.name, "subject", msg.Subject(), "error", err)
		terminateMsg(msg, rt.name, "malformed event")
		return
	}

	hCtx, cancel := context.WithTimeout(ctx, rt.timeout)
	err = handler(hCtx, env)
	cancel()

	if err == nil {
		if ackErr := msg.Ack(); ackErr != nil {
			slog.Error("failed to ack processed event", "consumer", rt.name, "event_id", env.ID, "error", ackErr)
		}
		return
	}

	attempts := deliveryAttempts(msg)
	fd := failedDelivery{msg: msg, env: env, err: err, attempts: attempts}
	if errors.Is(err, ErrBadEventData) {
		slog.Error("terminating invalid event payload", "consumer", rt.name, "event_id", env.ID, "error", err)
		persistDeadLetter(ctx, rt, fd)
		terminateMsg(msg, rt.name, "invalid payload")
		return
	}
	handleTransientFailure(ctx, rt, fd)
}

type failedDelivery struct {
	msg      jetstream.Msg
	env      outbox.Envelope
	err      error
	attempts int32
}

func handleTransientFailure(ctx context.Context, rt consumerRuntime, fd failedDelivery) {
	if int(fd.attempts) < rt.maxDeliver {
		slog.Warn("transient consumer error; scheduling redelivery",
			"consumer", rt.name, "event_id", fd.env.ID, "attempt", fd.attempts, "max_deliver", rt.maxDeliver, "error", fd.err)
		if nakErr := fd.msg.NakWithDelay(rt.nakDelay); nakErr != nil {
			slog.Error("failed to nak consumer message", "consumer", rt.name, "event_id", fd.env.ID, "error", nakErr)
		}
		return
	}
	slog.Error("max delivery attempts exhausted; moving event to dead_letter",
		"consumer", rt.name, "event_id", fd.env.ID, "attempts", fd.attempts, "error", fd.err)
	persistDeadLetter(ctx, rt, fd)
	terminateMsg(fd.msg, rt.name, "max deliver exhausted")
}

func persistDeadLetter(ctx context.Context, rt consumerRuntime, fd failedDelivery) {
	if rt.deadLetter == nil {
		return
	}
	entry := DeadLetterEntry{
		TenantID: fd.env.TenantID,
		Consumer: rt.name,
		EventID:  fd.env.ID,
		Subject:  fd.msg.Subject(),
		Payload:  fd.msg.Data(),
		ErrorMsg: fd.err.Error(),
		Attempts: fd.attempts,
	}
	if dlErr := rt.deadLetter.Write(ctx, entry); dlErr != nil {
		slog.Error("failed to persist dead_letter row", "consumer", rt.name, "event_id", fd.env.ID, "error", dlErr)
	}
}

func deliveryAttempts(msg jetstream.Msg) int32 {
	meta, err := msg.Metadata()
	if err != nil || meta == nil || meta.NumDelivered == 0 {
		return 1
	}
	return int32(meta.NumDelivered)
}

func terminateMsg(msg jetstream.Msg, consumerName, reason string) {
	if termErr := msg.Term(); termErr != nil {
		slog.Error("failed to terminate event", "consumer", consumerName, "reason", reason, "error", termErr)
	}
}
