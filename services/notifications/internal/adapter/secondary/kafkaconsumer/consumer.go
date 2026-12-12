// Package kafkaconsumer consumes hm.orders.events into the notifications
// feed. The consumer is the engine-neutral pkg/eventbus contract, so the
// same code runs on every broker-role engine (kafka/redpanda/nisshi via
// pkg/kafka, NATS JetStream via pkg/nats — chosen in cmd by BROKER_TYPE).
// Retries live in the engine adapter's consume loop; after the last attempt
// the record goes to the dead-letter topic so one poison message never
// blocks the partition.
package kafkaconsumer

import (
	"context"
	"log/slog"

	"github.com/someguy3021/hypermarket-platform/pkg/eventbus"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/usecase/feed"
)

// Consumer wires the event-bus messages into the feed use case.
type Consumer struct {
	svc *feed.Service
	pub eventbus.Publisher
	dlq string
	log *slog.Logger
}

func New(svc *feed.Service, pub eventbus.Publisher, dlqTopic string, log *slog.Logger) *Consumer {
	return &Consumer{svc: svc, pub: pub, dlq: dlqTopic, log: log}
}

// Consume joins the consumer group through the engine adapter; it returns
// after the group is set up (the poll loop runs until ctx is cancelled).
func (c *Consumer) Consume(ctx context.Context, consumer eventbus.Consumer, group, topic string) error {
	return consumer.Subscribe(ctx, topic, group, c.handle, c.deadLetter)
}

func (c *Consumer) handle(ctx context.Context, msg eventbus.Message) error {
	eventType := msg.Headers[eventbus.HeaderEventType]
	orderID := string(msg.Key)
	total, failureReason, err := feed.DecodeSnapshot(msg.Value)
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
func (c *Consumer) deadLetter(ctx context.Context, msg eventbus.Message, cause error) {
	c.log.Error("dead-lettering record",
		"topic", msg.Topic,
		"cause", cause,
	)
	if c.pub == nil || c.dlq == "" {
		return
	}
	if err := c.pub.Publish(ctx, c.dlq, msg.Key, msg.Value, msg.Headers[eventbus.HeaderEventType]); err != nil {
		c.log.Error("failed to publish to DLQ", "error", err)
	}
}
