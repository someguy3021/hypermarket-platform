// Package outboxrelay publishes unpublished outbox rows to the event bus and
// marks them published (the transactional outbox pattern; the Lamoda/Ozon
// write-up in blueprint §7 is the reference). At-least-once delivery: a
// crash between publish and mark replays the event, so consumers must dedupe
// by (order_id, event_type). The publisher is the engine-neutral
// pkg/eventbus contract — Kafka-API engines (pkg/kafka) and NATS (pkg/nats)
// are wired in cmd by BROKER_TYPE (ADR 2026-12-11).
package outboxrelay

import (
	"context"
	"log/slog"
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/eventbus"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

// OutboxRow is one unpublished event with its database row id.
type OutboxRow struct {
	RowID int64
	Event checkout.OutboxEvent
}

// Store reads and marks outbox rows.
type Store interface {
	FetchUnpublished(ctx context.Context, limit int) ([]OutboxRow, error)
	MarkPublished(ctx context.Context, rowIDs []int64) error
}

// Relay is the polling publisher loop.
type Relay struct {
	store     Store
	publisher eventbus.Publisher
	topic     string
	interval  time.Duration
	batchSize int
	log       *slog.Logger
}

func New(store Store, publisher eventbus.Publisher, topic string, interval time.Duration, batchSize int, log *slog.Logger) *Relay {
	if batchSize < 1 {
		batchSize = 100
	}
	return &Relay{
		store:     store,
		publisher: publisher,
		topic:     topic,
		interval:  interval,
		batchSize: batchSize,
		log:       log,
	}
}

// Run polls until ctx is cancelled. A failed batch is retried whole on the
// next tick, preserving per-order event order.
func (r *Relay) Run(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	r.log.Info("outbox relay started", "topic", r.topic, "interval", r.interval)
	for {
		select {
		case <-ctx.Done():
			r.log.Info("outbox relay stopped")
			return
		case <-ticker.C:
			r.tick(ctx)
		}
	}
}

func (r *Relay) tick(ctx context.Context) {
	rows, err := r.store.FetchUnpublished(ctx, r.batchSize)
	if err != nil {
		r.log.Warn("outbox fetch failed", "error", err)
		return
	}
	if len(rows) == 0 {
		return
	}

	// Per-order ordering: the batch is sorted by row id, and the publisher
	// keys by order id, so an order's events keep their order on the
	// Kafka-API engines (one partition); NATS weakens cross-message order —
	// consumers dedupe either way (04-deploy-profiles.md §4.3).
	published := make([]int64, 0, len(rows))
	for _, row := range rows {
		err := r.publisher.Publish(ctx, r.topic, []byte(row.Event.AggregateID), row.Event.Payload, row.Event.EventType)
		if err != nil {
			// Stop this batch at the first failure: rows stay unpublished,
			// order is preserved for the next tick.
			r.log.Warn("outbox publish failed, will retry",
				"event", row.Event.EventType,
				"order_id", row.Event.AggregateID,
				"error", err)
			break
		}
		published = append(published, row.RowID)
	}
	if len(published) == 0 {
		return
	}
	if err := r.store.MarkPublished(ctx, published); err != nil {
		// Published but unmarked: a replay is possible, consumers dedupe.
		r.log.Warn("outbox mark published failed (replay possible)", "error", err)
	}
	r.log.Debug("outbox batch published", "count", len(published))
}
