// Package kafkaconsumer feeds hm.orders.events into analytics. Prometheus
// counters are bumped here so Grafana sees live numbers without polling.
// The consumer is the engine-neutral pkg/eventbus contract: the same code
// runs on kafka/redpanda/nisshi (pkg/kafka) and NATS JetStream (pkg/nats),
// chosen in cmd by BROKER_TYPE (ADR 2026-12-11).
package kafkaconsumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/someguy3021/hypermarket-platform/pkg/eventbus"
	"github.com/someguy3021/hypermarket-platform/services/analytics/internal/usecase/analytics"
)

var (
	ordersIngested = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "hm",
		Subsystem: "analytics",
		Name:      "orders_total",
		Help:      "Order events ingested by status.",
	}, []string{"status"})
	revenueIngested = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "hm",
		Subsystem: "analytics",
		Name:      "revenue_minor_total",
		Help:      "Order revenue ingested (minor units) by status.",
	}, []string{"status"})
)

// Consumer wires event-bus messages into the analytics use case.
type Consumer struct {
	svc *analytics.Service
	log *slog.Logger
}

func New(svc *analytics.Service, log *slog.Logger) *Consumer {
	return &Consumer{svc: svc, log: log}
}

// Consume joins the consumer group through the engine adapter; it returns
// after the group is set up (the poll loop runs until ctx is cancelled).
func (c *Consumer) Consume(ctx context.Context, consumer eventbus.Consumer, group, topic string) error {
	return consumer.Subscribe(ctx, topic, group, c.handle, nil)
}

func (c *Consumer) handle(ctx context.Context, msg eventbus.Message) error {
	// Delivery id: topic + engine timestamp — dedup across replays stays in
	// the repository's unique(delivery_id) constraint.
	deliveryID := fmt.Sprintf("%s-%d", msg.Topic, msg.Timestamp.UnixNano())
	orderID := string(msg.Key)
	status := msg.Headers[eventbus.HeaderEventType]
	if status != "" && strings.HasPrefix(status, "order.") {
		status = strings.TrimPrefix(status, "order.")
	}
	total := decodeTotal(msg.Value)

	inserted, err := c.svc.Ingest(ctx, analytics.IngestEvent{
		DeliveryID: deliveryID,
		OrderID:    orderID,
		Status:     status,
		TotalMinor: total,
		OccurredAt: timeOf(msg.Timestamp),
	})
	if err != nil {
		return err
	}
	if inserted {
		ordersIngested.WithLabelValues(status).Inc()
		revenueIngested.WithLabelValues(status).Add(float64(total))
		c.log.Info("ingested", "order_id", orderID, "event", status)
	}
	return nil
}

func decodeTotal(payload []byte) int64 {
	// The snapshot JSON has total.minor_units; decode without a struct type.
	var snap struct {
		Total struct {
			MinorUnits int64 `json:"minor_units"`
		} `json:"total"`
	}
	if err := json.Unmarshal(payload, &snap); err != nil {
		return 0
	}
	return snap.Total.MinorUnits
}

func timeOf(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now()
	}
	return t
}
