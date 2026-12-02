// Package feed is the notifications application layer: ingest order events
// into the feed and serve it to clients. Ingestion is idempotent per
// (order_id, event_type) — the outbox relay is at-least-once, so replays
// must not duplicate entries.
package feed

import (
	"context"
	"errors"

	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/domain/notification"
)

// ErrInvalidQuery signals malformed feed input.
var ErrInvalidQuery = errors.New("feed: invalid query")

// IngestEvent is one consumed order event (payload already decoded).
type IngestEvent struct {
	OrderID   string
	EventType string
	// Decoded payload fields the text templates use.
	Total         notification.SnapshotTotal
	FailureReason string
}

// FeedQuery is a keyset-paginated feed request.
type FeedQuery struct {
	OrderID string
	Cursor  string
	Limit   int
}

// Repository is the driven port.
type Repository interface {
	// Insert adds the entry; returns false when it was a duplicate
	// (same order_id + event_type already ingested).
	Insert(ctx context.Context, n notification.Notification) (bool, error)
	// List returns one page plus the next opaque cursor ("" at the end).
	List(ctx context.Context, q FeedQuery) ([]notification.Notification, string, error)
}
