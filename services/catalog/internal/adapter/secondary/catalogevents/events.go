// Package catalogevents moves catalog product-change events over the
// event-bus role (engine-neutral pkg/eventbus: Kafka-API engines, NATS).
// The publisher emits one event per committed write; the consumer feeds
// the same event back into the use case, so every replica — including the
// writer's peers — invalidates its L1 and the shared L2 keys.
package catalogevents

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/someguy3021/hypermarket-platform/pkg/eventbus"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

// Publisher implements catalog.ChangePublisher on the event bus.
type Publisher struct {
	bus   eventbus.Publisher
	topic string
	log   *slog.Logger
}

// NewPublisher wraps the engine publisher; topic comes from config.
func NewPublisher(bus eventbus.Publisher, topic string, log *slog.Logger) *Publisher {
	return &Publisher{bus: bus, topic: topic, log: log}
}

// ProductChanged publishes the change event. Best-effort by contract: a
// failed publish only delays other replicas' invalidation by one TTL, so
// it logs a warning instead of failing the write.
func (p *Publisher) ProductChanged(ctx context.Context, productID, sku string) {
	raw, err := json.Marshal(catalog.ProductChangedEvent{ProductID: productID, SKU: sku})
	if err != nil {
		p.log.Warn("catalog event marshal", "error", err)
		return
	}
	if err := p.bus.Publish(ctx, p.topic, []byte(productID), raw, catalog.EventTypeProductChanged); err != nil {
		p.log.Warn("catalog event publish", "error", err, "product_id", productID)
	}
}

// StartConsumer subscribes the group and loops until ctx is cancelled,
// invalidating the local use case caches on every foreign change. It
// blocks; run it in a goroutine from the composition root (same shape as
// the embedding indexer).
func StartConsumer(ctx context.Context, consumer eventbus.Consumer, topic, group string, svc *catalog.Service, log *slog.Logger) error {
	return consumer.Subscribe(ctx, topic, group, func(ctx context.Context, msg eventbus.Message) error {
		var ev catalog.ProductChangedEvent
		if err := json.Unmarshal(msg.Value, &ev); err != nil {
			// Poison payload: commit it and move on — invalidation is
			// idempotent and the next event for the product re-syncs us.
			log.Warn("catalog event unmarshal", "error", err)
			return nil
		}
		svc.HandleProductChanged(ctx, ev.ProductID)
		return nil
	}, nil)
}
