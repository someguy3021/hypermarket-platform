package feed

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/domain/notification"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// Service orchestrates the notifications feed.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Ingest consumes one order event into the feed. Duplicates (at-least-once
// delivery from the outbox relay) are silently dropped; unknown event types
// are invalid input and must be dead-lettered by the consumer.
func (s *Service) Ingest(ctx context.Context, event IngestEvent) (bool, error) {
	ctx, done := obs.Span(ctx, "feed.Ingest")
	defer done()

	if event.OrderID == "" {
		return false, fmt.Errorf("%w: order_id is required", ErrInvalidQuery)
	}
	if _, err := uuid.Parse(event.OrderID); err != nil {
		return false, fmt.Errorf("%w: order_id must be a UUID", ErrInvalidQuery)
	}

	payload := notification.SnapshotPayload{
		Total:         event.Total,
		FailureReason: event.FailureReason,
	}
	n, err := notification.FromEvent(uuid.NewString(), event.OrderID, event.EventType, payload)
	if err != nil {
		return false, err
	}
	return s.repo.Insert(ctx, n)
}

// List returns one page of the feed, newest first.
func (s *Service) List(ctx context.Context, q FeedQuery) ([]notification.Notification, string, error) {
	ctx, span := otel.Tracer("hm").Start(ctx, "feed.List")
	defer span.End()

	if q.Limit <= 0 {
		q.Limit = defaultPageSize
	}
	if q.Limit > maxPageSize {
		q.Limit = maxPageSize
	}
	return s.repo.List(ctx, q)
}

// DecodeSnapshot parses the outbox payload JSON into ingest fields.
func DecodeSnapshot(raw []byte) (notification.SnapshotTotal, string, error) {
	var payload notification.SnapshotPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return notification.SnapshotTotal{}, "", fmt.Errorf("decode order snapshot: %w", err)
	}
	return payload.Total, payload.FailureReason, nil
}
