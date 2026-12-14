package consumer

import (
	"context"
	"fmt"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/tiennguyen2406/MiniProject/pkg/inbox"
	"github.com/tiennguyen2406/MiniProject/pkg/outbox"
	"github.com/tiennguyen2406/MiniProject/services/stock/internal/usecase"
)

const (
	// ConsumerName is stored in mini_stock.inbox.consumer.
	ConsumerName = "stock.reserve"
	// DurableName is the JetStream durable consumer identifier.
	DurableName = "stock-reserve"
)

// Run consumes order.approved and order.cancelled events from JetStream until ctx is cancelled.
func Run(ctx context.Context, js jetstream.JetStream, uc *usecase.StockUsecase, dl inbox.DeadLetterWriter) error {
	cfg := inbox.ConsumerConfig{
		StreamName:  outbox.StreamName,
		DurableName: DurableName,
		Subjects: []string{
			outbox.EventOrderApproved,
			outbox.EventOrderCancelled,
		},
		MaxDeliver: inbox.DefaultMaxDeliver,
		DeadLetter: dl,
	}
	return inbox.RunConsumer(ctx, js, cfg, func(hCtx context.Context, env outbox.Envelope) error {
		switch env.Type {
		case outbox.EventOrderApproved:
			return uc.ReserveForOrder(hCtx, ConsumerName, env)
		case outbox.EventOrderCancelled:
			return uc.ReleaseForOrder(hCtx, ConsumerName, env)
		default:
			return fmt.Errorf("%w: unexpected event type %s", inbox.ErrBadEventData, env.Type)
		}
	})
}
