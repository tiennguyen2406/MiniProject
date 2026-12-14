package consumer

import (
	"context"
	"fmt"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/tiennguyen2406/MiniProject/pkg/inbox"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
	"github.com/tiennguyen2406/MiniProject/services/order/internal/usecase"
)

const (
	// ConsumerName is stored in mini_order.inbox.consumer.
	ConsumerName = "order.reservation_result"
	// DurableName is the JetStream durable consumer identifier.
	DurableName = "order-reservation-result"
)

// Run consumes reservation held/failed events from JetStream until ctx is cancelled.
func Run(ctx context.Context, js jetstream.JetStream, uc *usecase.OrderUsecase, dl inbox.DeadLetterWriter) error {
	cfg := inbox.ConsumerConfig{
		StreamName:  outbox.StreamName,
		DurableName: DurableName,
		Subjects: []string{
			outbox.EventReservationHeld,
			outbox.EventReservationFailed,
		},
		MaxDeliver: inbox.DefaultMaxDeliver,
		DeadLetter: dl,
	}
	return inbox.RunConsumer(ctx, js, cfg, func(hCtx context.Context, env outbox.Envelope) error {
		switch env.Type {
		case outbox.EventReservationHeld:
			return uc.HandleReservationResult(hCtx, ConsumerName, env, true)
		case outbox.EventReservationFailed:
			return uc.HandleReservationResult(hCtx, ConsumerName, env, false)
		default:
			return fmt.Errorf("%w: unexpected event type %s", inbox.ErrBadEventData, env.Type)
		}
	})
}
