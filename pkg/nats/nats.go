// Package nats is the NATS JetStream plumbing behind the same eventbus seam
// as pkg/kafka (ADR 2026-12-11): it is the nano deploy profile's event-bus
// engine — a single Go binary measured in tens of MB instead of a Kafka JVM.
// JetStream durable consumers approximate Kafka consumer groups; delivery is
// at-least-once, so consumers keep their (order_id, event_type) dedupe —
// see docs/architecture/04-deploy-profiles.md §4.3.
package nats

import (
	"context"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"

	"github.com/someguy3021/hypermarket-platform/pkg/eventbus"
)

// Config is the client configuration (env-driven by services).
type Config struct {
	URL      string
	ClientID string
	// StreamName and Subjects configure the JetStream stream the adapter
	// ensures at startup (idempotent). Defaults cover hm.orders.> so the
	// orders topic and its DLQ land in one stream, mirroring the Kafka
	// topic layout.
	StreamName string
	Subjects   []string
}

func (c Config) stream() string {
	if c.StreamName == "" {
		return "ORDERS"
	}
	return c.StreamName
}

func (c Config) streamSubjects() []string {
	if len(c.Subjects) == 0 {
		return []string{"hm.orders.>"}
	}
	return c.Subjects
}

// connect joins the server; a down server fails the boot fast instead of
// silently dropping events (parity with pkg/kafka's broker ping).
func connect(cfg Config) (*nats.Conn, nats.JetStreamContext, error) {
	if cfg.URL == "" {
		return nil, nil, fmt.Errorf("nats: no NATS_URL configured")
	}
	nc, err := nats.Connect(cfg.URL,
		nats.Name(cfg.ClientID),
		nats.Timeout(10*time.Second),
		nats.RetryOnFailedConnect(false),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("nats: connect: %w", err)
	}
	js, err := nc.JetStream(nats.MaxWait(10 * time.Second))
	if err != nil {
		nc.Close()
		return nil, nil, fmt.Errorf("nats: jetstream context: %w", err)
	}
	return nc, js, nil
}

// ensureStream creates the stream if missing (idempotent; a JetStream
// publish without a stream would fail with "no responders").
func ensureStream(js nats.JetStreamContext, cfg Config) error {
	name := cfg.stream()
	if _, err := js.StreamInfo(name); err == nil {
		return nil
	} else if err != nats.ErrStreamNotFound {
		return fmt.Errorf("nats: stream info %s: %w", name, err)
	}
	_, err := js.AddStream(&nats.StreamConfig{
		Name:      name,
		Subjects:  cfg.streamSubjects(),
		Retention: nats.LimitsPolicy,
		Storage:   nats.FileStorage,
	})
	if err != nil {
		return fmt.Errorf("nats: add stream %s: %w", name, err)
	}
	return nil
}

// Publisher writes synchronously (server ack) and satisfies eventbus.Publisher.
type Publisher struct {
	conn *nats.Conn
	js   nats.JetStreamContext
}

// NewPublisher connects and ensures the stream exists.
func NewPublisher(ctx context.Context, cfg Config) (*Publisher, error) {
	nc, js, err := connect(cfg)
	if err != nil {
		return nil, err
	}
	if err := ensureStream(js, cfg); err != nil {
		nc.Close()
		return nil, err
	}
	_ = ctx // parity with the kafka constructor signature; connect has its own timeout
	return &Publisher{conn: nc, js: js}, nil
}

// Publish writes one message and waits for the JetStream server ack.
// The aggregate key rides in the event_key header (NATS has no record key)
// and doubles into Nats-Msg-Id for the server-side dedupe window.
func (p *Publisher) Publish(_ context.Context, topic string, key []byte, value []byte, eventType string) error {
	msg := nats.NewMsg(topic)
	msg.Data = value
	if eventType != "" {
		msg.Header.Set(eventbus.HeaderEventType, eventType)
	}
	if len(key) > 0 {
		msg.Header.Set(eventbus.HeaderKey, string(key))
		msg.Header.Set("Nats-Msg-Id", fmt.Sprintf("%s-%s", eventType, key))
	}
	// Publish waits for the server ack within the JetStream context's
	// MaxWait (set in connect); PublishMsg itself takes no wait option.
	if _, err := p.js.PublishMsg(msg); err != nil {
		return fmt.Errorf("nats: publish %s: %w", topic, err)
	}
	return nil
}

// Close drains and releases the connection.
func (p *Publisher) Close() error {
	p.conn.Close()
	return nil
}

// ConsumerGroup adapts JetStream durable consumers to eventbus.Consumer.
type ConsumerGroup struct {
	cfg         Config
	maxAttempts int
}

// NewConsumerGroup captures the client config and retry budget; Subscribe
// creates the durable pull consumer.
func NewConsumerGroup(cfg Config, maxAttempts int) *ConsumerGroup {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	return &ConsumerGroup{cfg: cfg, maxAttempts: maxAttempts}
}

// Subscribe creates the durable pull consumer named `group` on topic and
// starts the fetch loop until ctx is cancelled. Semantics match pkg/kafka:
// up to maxAttempts handler attempts with backoff, then deadLetter (when
// set) and Ack either way, so the stream never blocks on a poison message.
func (g *ConsumerGroup) Subscribe(ctx context.Context, topic string, group string, handler eventbus.Handler, deadLetter eventbus.DeadLetterFunc) error {
	if g.cfg.URL == "" {
		return fmt.Errorf("nats: no NATS_URL configured")
	}
	nc, js, err := connect(g.cfg)
	if err != nil {
		return err
	}
	if err := ensureStream(js, g.cfg); err != nil {
		nc.Close()
		return err
	}
	sub, err := js.PullSubscribe(topic, group, nats.BindStream(g.cfg.stream()))
	if err != nil {
		nc.Close()
		return fmt.Errorf("nats: pull subscribe %s (durable %s): %w", topic, group, err)
	}
	go g.loop(ctx, nc, sub, handler, deadLetter)
	return nil
}

// Close is a no-op: each Subscribe owns its connection and closes it when
// its loop exits.
func (g *ConsumerGroup) Close() {}

func (g *ConsumerGroup) loop(ctx context.Context, nc *nats.Conn, sub *nats.Subscription, handler eventbus.Handler, deadLetter eventbus.DeadLetterFunc) {
	defer nc.Close()
	for {
		// MaxWait only, NOT nats.Context: with a context Fetch waits for the
		// FULL batch until cancellation (partial batches never return), so a
		// quiet topic would look dead. ctx is checked between fetches.
		msgs, err := sub.Fetch(16, nats.MaxWait(2*time.Second))
		if ctx.Err() != nil {
			return
		}
		if err != nil && err != nats.ErrTimeout {
			continue // transient fetch error; poll continues
		}
		for _, m := range msgs {
			msg := toMessage(m)
			var lastErr error
			for attempt := 0; attempt < g.maxAttempts; attempt++ {
				if err := handler(ctx, msg); err == nil {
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
			// Ack on success and after dead-lettering, commit-parity with
			// the kafka loop; a crash before Ack replays (at-least-once).
			_ = m.AckSync()
		}
	}
}

func toMessage(m *nats.Msg) eventbus.Message {
	headers := make(map[string]string, len(m.Header))
	for k := range m.Header {
		headers[k] = m.Header.Get(k)
	}
	ts := time.Now()
	if md, err := m.Metadata(); err == nil {
		ts = md.Timestamp
	}
	return eventbus.Message{
		Topic:     m.Subject,
		Key:       []byte(m.Header.Get(eventbus.HeaderKey)),
		Value:     m.Data,
		Headers:   headers,
		Timestamp: ts,
	}
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt+1) * 200 * time.Millisecond
	if d > time.Second {
		d = time.Second
	}
	return d
}
