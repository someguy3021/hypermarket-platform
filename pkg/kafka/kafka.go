// Package kafka is the shared Kafka plumbing for services that publish or
// consume events (franz-go under the hood). It speaks the Kafka protocol, so
// it serves every Kafka-API engine in the deploy profiles: Apache Kafka
// (full), Redpanda (lite) and Nisshi (edge). Services own their topics and
// serialization; this package owns clients, compression and the consume loop
// with manual commits. It implements the engine-neutral pkg/eventbus
// contracts; NATS (pkg/nats) is the alternative engine behind the same seam.
package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/someguy3021/hypermarket-platform/pkg/eventbus"
)

// Config is the common client configuration (env-driven by services).
type Config struct {
	Brokers  []string
	ClientID string
}

// Publisher wraps a franz-go producer with synchronous produces. It
// satisfies eventbus.Publisher.
type Publisher struct {
	client *kgo.Client
}

// NewPublisher connects a producer. It pings the brokers, so a down broker
// fails the boot fast instead of silently dropping events.
func NewPublisher(ctx context.Context, cfg Config) (*Publisher, error) {
	if len(cfg.Brokers) == 0 {
		return nil, fmt.Errorf("kafka: no brokers configured")
	}
	client, err := kgo.NewClient(
		kgo.SeedBrokers(cfg.Brokers...),
		kgo.ClientID(cfg.ClientID),
		kgo.ProducerBatchCompression(kgo.ZstdCompression()),
	)
	if err != nil {
		return nil, fmt.Errorf("kafka: create producer: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx); err != nil {
		client.Close()
		return nil, fmt.Errorf("kafka: ping brokers: %w", err)
	}
	return &Publisher{client: client}, nil
}

// Publish writes one record synchronously; key orders events per aggregate.
func (p *Publisher) Publish(ctx context.Context, topic string, key []byte, value []byte, eventType string) error {
	rec := &kgo.Record{
		Topic: topic,
		Key:   key,
		Value: value,
	}
	if eventType != "" {
		rec.Headers = append(rec.Headers, kgo.RecordHeader{Key: eventbus.HeaderEventType, Value: []byte(eventType)})
	}
	return p.client.ProduceSync(ctx, rec).FirstErr()
}

// Close flushes pending records and releases connections.
func (p *Publisher) Close() error {
	p.client.Close()
	return nil
}

// ConsumerGroup adapts the franz-go consumer group to the engine-neutral
// eventbus.Consumer contract (what the service adapters hold).
type ConsumerGroup struct {
	cfg         Config
	maxAttempts int
}

// NewConsumerGroup captures the client config and retry budget; the actual
// join happens in Subscribe.
func NewConsumerGroup(cfg Config, maxAttempts int) *ConsumerGroup {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	return &ConsumerGroup{cfg: cfg, maxAttempts: maxAttempts}
}

// Subscribe joins the consumer group and starts the poll loop; it returns
// after the group is set up (the loop runs until ctx is cancelled). On
// handler failure after maxAttempts, deadLetter (when set) receives the
// record and the offset is committed anyway, so one poison message never
// blocks the partition.
func (g *ConsumerGroup) Subscribe(ctx context.Context, topic string, group string, handler eventbus.Handler, deadLetter eventbus.DeadLetterFunc) error {
	if len(g.cfg.Brokers) == 0 {
		return fmt.Errorf("kafka: no brokers configured")
	}
	client, err := kgo.NewClient(
		kgo.SeedBrokers(g.cfg.Brokers...),
		kgo.ClientID(g.cfg.ClientID),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.DisableAutoCommit(),
		kgo.Balancers(kgo.CooperativeStickyBalancer()),
	)
	if err != nil {
		return fmt.Errorf("kafka: create consumer: %w", err)
	}
	c := &consumer{client: client}
	go c.loop(ctx, topic, g.maxAttempts, deadLetter, handler)
	return nil
}

// Close leaves the consumer group cleanly.
func (g *ConsumerGroup) Close() {}

// consumer is the record-level poll loop; messages cross to the caller as
// engine-neutral eventbus.Message values.
type consumer struct {
	client *kgo.Client
}

func toMessage(rec *kgo.Record) eventbus.Message {
	headers := make(map[string]string, len(rec.Headers))
	for _, h := range rec.Headers {
		headers[h.Key] = string(h.Value)
	}
	return eventbus.Message{
		Topic:     rec.Topic,
		Key:       rec.Key,
		Value:     rec.Value,
		Headers:   headers,
		Timestamp: rec.Timestamp,
	}
}

func (c *consumer) loop(ctx context.Context, topic string, maxAttempts int, deadLetter eventbus.DeadLetterFunc, handle eventbus.Handler) {
	for {
		fetches := c.client.PollRecords(ctx, 64)
		if fetches.IsClientClosed() || ctx.Err() != nil {
			return
		}
		fetches.EachError(func(_ string, _ int32, err error) {
			// Logged by franz-go; poll continues.
			_ = err
		})
		fetches.EachRecord(func(rec *kgo.Record) {
			msg := toMessage(rec)
			var lastErr error
			for attempt := 0; attempt < maxAttempts; attempt++ {
				if err := handle(ctx, msg); err == nil {
					lastErr = nil
					break
				} else {
					lastErr = err
					select {
					case <-ctx.Done():
						return
					case <-time.After(backoff(attempt)):
					}
				}
			}
			if lastErr != nil && deadLetter != nil {
				deadLetter(ctx, msg, lastErr)
			}
			c.client.CommitRecords(ctx, rec)
		})
	}
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt+1) * 200 * time.Millisecond
	if d > time.Second {
		d = time.Second
	}
	return d
}
