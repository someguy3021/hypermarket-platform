// Package kafka is the shared Kafka plumbing for services that publish or
// consume events (franz-go under the hood). Services own their topics and
// serialization; this package owns clients, compression and the consume
// loop with manual commits.
package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// Config is the common client configuration (env-driven by services).
type Config struct {
	Brokers  []string
	ClientID string
}

// Publisher wraps a franz-go producer with synchronous produces.
type Publisher struct {
	client *kgo.Client
}

// NewPublisher connects a producer. It pings the brokers, so a down Kafka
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
		rec.Headers = append(rec.Headers, kgo.RecordHeader{Key: "event_type", Value: []byte(eventType)})
	}
	return p.client.ProduceSync(ctx, rec).FirstErr()
}

// Close flushes pending records and releases connections.
func (p *Publisher) Close() {
	p.client.Close()
}

// Handler processes one consumed record. Returning an error makes the
// consumer loop hand the record to the caller's dead-letter path.
type Handler func(ctx context.Context, rec *kgo.Record) error

// Consumer reads a topic in a consumer group with manual commits: a record
// is committed only after the handler (or the dead-letter path) accepted it.
type Consumer struct {
	client *kgo.Client
}

// NewConsumer joins a consumer group and starts polling in a background
// goroutine. On handler failure after maxAttempts, deadLetter (when set)
// receives the record and the offset is committed anyway, so one poison
// message never blocks the partition.
func NewConsumer(ctx context.Context, cfg Config, group, topic string, maxAttempts int, deadLetter func(ctx context.Context, rec *kgo.Record, cause error), handle Handler) (*Consumer, error) {
	if len(cfg.Brokers) == 0 {
		return nil, fmt.Errorf("kafka: no brokers configured")
	}
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	client, err := kgo.NewClient(
		kgo.SeedBrokers(cfg.Brokers...),
		kgo.ClientID(cfg.ClientID),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.DisableAutoCommit(),
		kgo.Balancers(kgo.CooperativeStickyBalancer()),
	)
	if err != nil {
		return nil, fmt.Errorf("kafka: create consumer: %w", err)
	}
	c := &Consumer{client: client}
	go c.loop(ctx, maxAttempts, deadLetter, handle)
	return c, nil
}

func (c *Consumer) loop(ctx context.Context, maxAttempts int, deadLetter func(context.Context, *kgo.Record, error), handle Handler) {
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
			var lastErr error
			for attempt := 0; attempt < maxAttempts; attempt++ {
				if err := handle(ctx, rec); err == nil {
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
			if lastErr != nil {
				if deadLetter != nil {
					deadLetter(ctx, rec, lastErr)
				}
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

// Close leaves the consumer group cleanly.
func (c *Consumer) Close() {
	c.client.Close()
}
