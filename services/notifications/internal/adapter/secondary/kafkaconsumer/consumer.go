// Package kafkaconsumer consumes hm.orders.events into the notifications
// feed. Retries live in pkg/kafka's consume loop; after the last attempt the
// record goes to the dead-letter topic so one poison message never blocks
// the partition.
package kafkaconsumer

import (
	"context"
	"log/slog"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/someguy3021/hypermarket-platform/pkg/kafka"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/usecase/feed"
)

// Consumer wires the raw Kafka records into the feed use case.
type Consumer struct {
	svc *feed.Service
	pub *kafka.Publisher
	dlq string
	log *slog.Logger
}

func New(svc *feed.Service, pub *kafka.Publisher, dlqTopic string, log *slog.Logger) *Consumer {
	return &Consumer{svc: svc, pub: pub, dlq: dlqTopic, log: log}
}

// Start joins the consumer group; it returns after the group is set up (the
// poll loop runs until ctx is cancelled).
func (c *Consumer) Start(ctx context.Context, cfg kafka.Config, group, topic string) error {
	_, err := kafka.NewConsumer(ctx, cfg, group, topic, 3, c.deadLetter, c.handle)
	return err
}

func (c *Consumer) handle(ctx context.Context, rec *kgo.Record) error {
	eventType := headerValue(rec, "event_type")
	orderID := string(rec.Key)
	total, failureReason, err := feed.DecodeSnapshot(rec.Value)
	if err != nil {
		return err
	}
	inserted, err := c.svc.Ingest(ctx, feed.IngestEvent{
		OrderID:       orderID,
		EventType:     eventType,
		Total:         total,
		FailureReason: failureReason,
	})
	if err != nil {
		return err
	}
	if inserted {
		c.log.Info("notification ingested", "order_id", orderID, "event", eventType)
	} else {
		c.log.Debug("duplicate event skipped", "order_id", orderID, "event", eventType)
	}
	return nil
}

// deadLetter parks a poison record on the DLQ topic with its cause.
func (c *Consumer) deadLetter(ctx context.Context, rec *kgo.Record, cause error) {
	c.log.Error("dead-lettering record",
		"topic", rec.Topic,
		"partition", rec.Partition,
		"offset", rec.Offset,
		"cause", cause,
	)
	if c.pub == nil || c.dlq == "" {
		return
	}
	if err := c.pub.Publish(ctx, c.dlq, rec.Key, rec.Value, headerValue(rec, "event_type")); err != nil {
		c.log.Error("failed to publish to DLQ", "error", err)
	}
}

func headerValue(rec *kgo.Record, key string) string {
	for _, h := range rec.Headers {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}
