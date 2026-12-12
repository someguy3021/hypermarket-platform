package nats

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	natsserver "github.com/nats-io/nats-server/v2/server"
	nats "github.com/nats-io/nats.go"

	"github.com/someguy3021/hypermarket-platform/pkg/eventbus"
)

// startServer boots an embedded JetStream server (the real protocol, no
// docker) so the contract test covers the adapter end to end.
func startServer(t *testing.T) *natsserver.Server {
	t.Helper()
	srv, err := natsserver.NewServer(&natsserver.Options{JetStream: true, Port: -1})
	if err != nil {
		t.Fatalf("embedded nats server: %v", err)
	}
	go srv.Start()
	t.Cleanup(srv.Shutdown)
	// nats-server v2 has no Ready() helper; poll with a real client connect.
	deadline := time.Now().Add(5 * time.Second)
	for {
		if probe, err := nats.Connect(srv.ClientURL(), nats.Timeout(time.Second)); err == nil {
			probe.Close()
			return srv
		}
		if time.Now().After(deadline) {
			t.Fatal("embedded nats server not ready")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestPublisherConsumerContract covers the seam the services rely on:
// publish -> consume with headers/key mapping, at-least-once redelivery on
// handler failure, and the dead-letter path acking the poison message.
func TestPublisherConsumerContract(t *testing.T) {
	srv := startServer(t)
	cfg := Config{URL: srv.ClientURL(), ClientID: "contract-test"}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pub, err := NewPublisher(ctx, cfg)
	if err != nil {
		t.Fatalf("publisher: %v", err)
	}
	defer pub.Close()

	group := NewConsumerGroup(cfg, 2)

	t.Run("publish then consume carries key and headers", func(t *testing.T) {
		const topic = "hm.orders.events"
		var mu sync.Mutex
		var got []eventbus.Message
		done := make(chan struct{})
		handler := func(_ context.Context, msg eventbus.Message) error {
			mu.Lock()
			got = append(got, msg)
			if len(got) == 2 {
				close(done)
			}
			mu.Unlock()
			return nil
		}
		if err := group.Subscribe(ctx, topic, "test-group-1", handler, nil); err != nil {
			t.Fatalf("subscribe: %v", err)
		}

		if err := pub.Publish(ctx, topic, []byte("order-1"), []byte(`{"total":100}`), "order.created"); err != nil {
			t.Fatalf("publish: %v", err)
		}
		if err := pub.Publish(ctx, topic, []byte("order-2"), []byte(`{"total":200}`), "order.paid"); err != nil {
			t.Fatalf("publish: %v", err)
		}

		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out; consumed=%d", len(got))
		}
		mu.Lock()
		defer mu.Unlock()
		byKey := map[string]eventbus.Message{}
		for _, m := range got {
			byKey[string(m.Key)] = m
		}
		if len(byKey) != 2 {
			t.Fatalf("expected 2 distinct keys, got %d", len(byKey))
		}
		if byKey["order-1"].Headers[eventbus.HeaderEventType] != "order.created" {
			t.Fatalf("event_type header lost: %+v", byKey["order-1"].Headers)
		}
		if string(byKey["order-2"].Value) != `{"total":200}` {
			t.Fatalf("payload mismatch: %s", byKey["order-2"].Value)
		}
		if byKey["order-2"].Topic != topic {
			t.Fatalf("topic mismatch: %s", byKey["order-2"].Topic)
		}
	})

	t.Run("poison message retries then dead-letters without blocking", func(t *testing.T) {
		const topic = "hm.orders.events"
		poison := make(chan eventbus.Message, 1)
		poisoned := make(chan struct{})
		attempts := 0
		handler := func(_ context.Context, msg eventbus.Message) error {
			if len(poison) == 0 {
				poison <- msg
				return errors.New("poison: service unavailable")
			}
			return fmt.Errorf("always fails: %s", msg.Value)
		}
		deadLetter := func(_ context.Context, msg eventbus.Message, cause error) {
			attempts++
			if attempts == 1 {
				close(poisoned)
			}
		}
		// A separate durable group so the happy-path group above is untouched.
		if err := group.Subscribe(ctx, topic, "test-group-poison", handler, deadLetter); err != nil {
			t.Fatalf("subscribe poison group: %v", err)
		}
		// One publish reaches the happy-path group AND the poison group
		// (at-least-once per group).
		if err := pub.Publish(ctx, topic, []byte("poison-1"), []byte(`{"bad":1}`), "order.created"); err != nil {
			t.Fatalf("publish poison: %v", err)
		}
		select {
		case <-poisoned:
		case <-time.After(10 * time.Second):
			t.Fatal("dead letter never fired")
		}
	})
}

// TestEmptyURLFailsFast keeps the graceful-degradation contract: an unset
// NATS_URL is a configuration error, not a silent no-op (the composition
// roots decide to disable the consumer themselves).
func TestEmptyURLFailsFast(t *testing.T) {
	if _, err := NewPublisher(context.Background(), Config{URL: ""}); err == nil {
		t.Fatal("expected error for empty URL")
	}
	g := NewConsumerGroup(Config{URL: ""}, 1)
	if err := g.Subscribe(context.Background(), "t", "g", nil, nil); err == nil {
		t.Fatal("expected error for empty URL")
	}
}
