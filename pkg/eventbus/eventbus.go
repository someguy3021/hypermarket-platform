// Package eventbus defines the engine-neutral contracts of the event-bus
// role (ADR 2026-12-11, deploy profiles full/lite/nano/edge). Kafka-API
// engines (pkg/kafka: kafka, redpanda, nisshi) and NATS JetStream (pkg/nats)
// both implement them; each service's composition root picks the adapter by
// BROKER_TYPE. No engine types (kgo.Record, nats.Msg) leak past this package.
package eventbus

import (
	"context"
	"time"
)

// Publisher writes one event synchronously. key orders events per aggregate
// (engine adapters translate it: Kafka partition key / NATS header + dedup id).
type Publisher interface {
	Publish(ctx context.Context, topic string, key []byte, value []byte, eventType string) error
	Close() error
}

// Message is one consumed event, stripped of engine framing.
type Message struct {
	Topic     string
	Key       []byte
	Value     []byte
	Headers   map[string]string
	Timestamp time.Time
}

// HeaderEventType carries the event type across engines (the Kafka adapter
// already used this header name; NATS mirrors it).
const HeaderEventType = "event_type"

// HeaderKey carries the aggregate key for engines without native keys (NATS).
const HeaderKey = "event_key"

// Handler processes one consumed message. Returning an error makes the
// consumer retry up to its max attempts before handing the message to the
// dead-letter path.
type Handler func(ctx context.Context, msg Message) error

// DeadLetterFunc parks a poison message after the last failed attempt; the
// engine adapter commits/acks either way, so one poison message never blocks
// the stream. Nil disables dead-lettering.
type DeadLetterFunc func(ctx context.Context, msg Message, cause error)

// Consumer joins a consumer group (group ≈ durable consumer on JetStream)
// and starts its poll loop; Subscribe returns once the group is set up and
// the loop runs until ctx is cancelled. Retry, dead-letter and ack/commit
// semantics live inside the engine adapter.
type Consumer interface {
	Subscribe(ctx context.Context, topic string, group string, handler Handler, deadLetter DeadLetterFunc) error
	Close()
}
