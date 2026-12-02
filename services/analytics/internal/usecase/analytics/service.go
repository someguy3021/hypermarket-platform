// Package analytics is the analytics application layer: ingest order
// events into daily aggregates and serve lifetime totals. Ingestion is
// idempotent per Kafka record key (delivery id) — the outbox relay is
// at-least-once.
package analytics

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
)

// ErrInvalidQuery signals malformed ingest input.
var ErrInvalidQuery = errors.New("analytics: invalid query")

// IngestEvent is one consumed order event.
type IngestEvent struct {
	DeliveryID  string // kafka record key+offset+partition composite
	OrderID     string
	Status      string // pending/paid/cancelled/reserved/failed
	TotalMinor  int64
	OccurredAt  time.Time // event time (fallback: now)
}

// Stats is the lifetime aggregate answer.
type Stats struct {
	OrdersTotal     int64
	RevenueMinorTot int64
	ByStatus        map[string]int64
	RevenueByStatus map[string]int64
	UpdatedAt       time.Time
}

// Repository is the driven port.
type Repository interface {
	// Ingest applies one event exactly once (delivery-id dedupe).
	Ingest(ctx context.Context, e IngestEvent) (bool, error)
	// Totals returns lifetime aggregates.
	Totals(ctx context.Context) (Stats, error)
}

// Service orchestrates analytics use cases.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Ingest consumes one event. Duplicates are dropped silently.
func (s *Service) Ingest(ctx context.Context, e IngestEvent) (bool, error) {
	ctx, done := obs.Span(ctx, "analytics.Ingest")
	defer done()

	if e.DeliveryID == "" || e.OrderID == "" {
		return false, fmt.Errorf("%w: delivery id and order id are required", ErrInvalidQuery)
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = time.Now()
	}
	return s.repo.Ingest(ctx, e)
}

// Totals returns lifetime aggregates.
func (s *Service) Totals(ctx context.Context) (Stats, error) {
	_, done := obs.Span(ctx, "analytics.Totals")
	defer done()
	return s.repo.Totals(ctx)
}
