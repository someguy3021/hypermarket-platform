package kafka

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/someguy3021/hypermarket-platform/pkg/eventbus"
)

// TestToMessageStripsEngineFraming: kgo.Record becomes the neutral
// eventbus.Message — headers land in the map, the event-type header is not
// special-cased here (consumers read it from Headers themselves).
func TestToMessageStripsEngineFraming(t *testing.T) {
	t.Parallel()

	rec := &kgo.Record{
		Topic: "hm.test.events",
		Key:   []byte("agg-1"),
		Value: []byte(`{"x":1}`),
		Headers: []kgo.RecordHeader{
			{Key: eventbus.HeaderEventType, Value: []byte("test.changed")},
			{Key: "trace", Value: []byte("abc")},
		},
		Timestamp: time.Unix(1700000000, 0),
	}
	msg := toMessage(rec)
	if msg.Topic != "hm.test.events" || string(msg.Key) != "agg-1" || string(msg.Value) != `{"x":1}` {
		t.Fatalf("framing mismatch: %+v", msg)
	}
	if msg.Headers[eventbus.HeaderEventType] != "test.changed" || msg.Headers["trace"] != "abc" {
		t.Fatalf("headers: %+v", msg.Headers)
	}
	if !msg.Timestamp.Equal(time.Unix(1700000000, 0)) {
		t.Fatalf("timestamp: %v", msg.Timestamp)
	}
}

// TestBackoffIsLinearAndCapped: 200ms per attempt up to the 1s ceiling —
// bounded retries stay fast, poison messages don't stall the partition.
func TestBackoffIsLinearAndCapped(t *testing.T) {
	t.Parallel()

	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{0, 200 * time.Millisecond},
		{1, 400 * time.Millisecond},
		{4, time.Second},
		{10, time.Second},
	}
	for _, c := range cases {
		if got := backoff(c.attempt); got != c.want {
			t.Fatalf("backoff(%d): got %v, want %v", c.attempt, got, c.want)
		}
	}
}

// TestSubscribeRequiresBrokers: the contract error fires before any
// client is built.
func TestSubscribeRequiresBrokers(t *testing.T) {
	t.Parallel()

	g := NewConsumerGroup(Config{}, 3)
	if err := g.Subscribe(context.Background(), "t", "g", func(context.Context, eventbus.Message) error { return nil }, nil); err == nil {
		t.Fatal("Subscribe without brokers must fail")
	}
}

// TestIntegrationPublishSubscribeRoundtrip: real broker round trip — the
// consumed event matches the published one, header event type crosses.
// Skips when no broker is reachable (TEST_KAFKA_BROKERS, default
// localhost:9094 — the compose kafka HOST listener, honestly advertised).
func TestIntegrationPublishSubscribeRoundtrip(t *testing.T) {
	brokers := os.Getenv("TEST_KAFKA_BROKERS")
	if brokers == "" {
		brokers = "localhost:9094"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	pub, err := NewPublisher(ctx, Config{Brokers: []string{brokers}, ClientID: "pkg-kafka-test"})
	if err != nil {
		t.Skipf("kafka broker unreachable (%s): %v", brokers, err)
	}
	defer func() { _ = pub.Close() }()

	topic := "hm.pkgkafka.test." + time.Now().Format("150405.000000000")
	got := make(chan eventbus.Message, 1)

	// The broker runs with auto-create disabled (KRaft default): create the
	// per-run topic explicitly via the kgo admin API, then settle the
	// group rebalance before publishing.
	admCl, err := kgo.NewClient(kgo.SeedBrokers(brokers))
	if err != nil {
		t.Fatalf("admin client: %v", err)
	}
	adm := kadm.NewClient(admCl)
	if _, err := adm.CreateTopics(ctx, 1, 1, nil, topic); err != nil {
		// A leftover topic from a crashed run is fine — reuse it.
		t.Logf("create topic (may already exist): %v", err)
	}
	adm.Close()

	group := NewConsumerGroup(Config{Brokers: []string{brokers}, ClientID: "pkg-kafka-test-consumer"}, 2)
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	if err := group.Subscribe(runCtx, topic, "pkg-kafka-test-group", func(_ context.Context, m eventbus.Message) error {
		select {
		case got <- m:
		default:
		}
		return nil
	}, nil); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	// Group rebalance settles after join; publish into the ready topic. A
	// fresh group (latest offset) sees records published after the join.
	time.Sleep(1 * time.Second)
	if err := pub.Publish(ctx, topic, []byte("agg-1"), []byte(`{"x":1}`), "pkg.test.changed"); err != nil {
		t.Fatalf("publish: %v", err)
	}

	select {
	case m := <-got:
		if string(m.Value) != `{"x":1}` {
			t.Fatalf("value: %s", m.Value)
		}
		if m.Headers[eventbus.HeaderEventType] != "pkg.test.changed" {
			t.Fatalf("event type header: %+v", m.Headers)
		}
		stop()
	case <-ctx.Done():
		t.Fatal("roundtrip timed out: consumed nothing in 40s")
	}
}
