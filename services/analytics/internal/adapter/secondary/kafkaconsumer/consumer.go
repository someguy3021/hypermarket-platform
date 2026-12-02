// Package kafkaconsumer feeds hm.orders.events into analytics. Prometheus
// counters are bumped here so Grafana sees live numbers without polling.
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
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/someguy3021/hypermarket-platform/pkg/kafka"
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

// Consumer wires Kafka records into the analytics use case.
type Consumer struct {
	svc *analytics.Service
	log *slog.Logger
}

func New(svc *analytics.Service, log *slog.Logger) *Consumer {
	return &Consumer{svc: svc, log: log}
}

// Start joins the consumer group; the poll loop runs until ctx cancels.
func (c *Consumer) Start(ctx context.Context, cfg kafka.Config, group, topic string) error {
	_, err := kafka.NewConsumer(ctx, cfg, group, topic, 3, nil, c.handle)
	return err
}

func (c *Consumer) handle(ctx context.Context, rec *kgo.Record) error {
	deliveryID := fmt.Sprintf("%s-%d-%d", rec.Topic, rec.Partition, rec.Offset)
	orderID := string(rec.Key)
	status := headerValue(rec, "event_type")
	if status != "" && strings.HasPrefix(status, "order.") {
		status = strings.TrimPrefix(status, "order.")
	}
	total := decodeTotal(rec.Value)

	inserted, err := c.svc.Ingest(ctx, analytics.IngestEvent{
		DeliveryID: deliveryID,
		OrderID:    orderID,
		Status:     status,
		TotalMinor: total,
		OccurredAt: timeOf(rec.Timestamp),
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

func headerValue(rec *kgo.Record, key string) string {
	for _, h := range rec.Headers {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}

func timeOf(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now()
	}
	return t
}
