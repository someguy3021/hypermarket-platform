// Integration tests for the notifications feed persistence. Set TEST_PG_DSN
// to enable (skipped otherwise); the suite applies the service's own
// migrations, so any empty database works.
package postgres

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/domain/notification"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/usecase/feed"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN is not set; integration test skipped")
	}
	return dsn
}

// newRepo migrates the scratch database and wipes the feed.
func newRepo(t *testing.T) *FeedRepository {
	t.Helper()
	dsn := testDSN(t)
	if err := Migrate(context.Background(), dsn, "up", slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	repo := NewFeedRepository(pool)
	if _, err := pool.Exec(context.Background(), `DELETE FROM notifications`); err != nil {
		t.Fatalf("reset: %v", err)
	}
	return repo
}

// TestIntegrationInsertDedupesPerOrderEvent: the same (order_id, event_type)
// replays must not duplicate — the outbox relay is at-least-once.
func TestIntegrationInsertDedupesPerOrderEvent(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	oid := uuid.NewString()
	n := notification.Notification{ID: uuid.NewString(), OrderID: oid, EventType: notification.EventOrderCreated, Text: "заказ создан"}

	first, err := repo.Insert(ctx, n)
	if err != nil || !first {
		t.Fatalf("first insert: (%v, %v)", first, err)
	}
	n.ID = uuid.NewString() // different id, same order+event pair
	second, err := repo.Insert(ctx, n)
	if err != nil || second {
		t.Fatalf("replay insert: (%v, %v), want (false, nil)", second, err)
	}
}

// TestIntegrationListCursorPagination: newest-first keyset pages without
// duplicates; the order_id filter narrows the scope.
func TestIntegrationListCursorPagination(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	oid := uuid.NewString()
	// A real order produces distinct event types over its lifetime; the
	// dedupe key is (order_id, event_type), so these are three live rows.
	events := []string{notification.EventOrderCreated, notification.EventOrderPaid, notification.EventOrderCancelled}
	for i, et := range events {
		n := notification.Notification{
			ID: uuid.NewString(), OrderID: oid,
			EventType: et, Text: "тело события",
		}
		if _, err := repo.Insert(ctx, n); err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
		// The keyset cursor is (created_at, id): real events are minutes
		// apart, so the test spacing must guarantee distinct timestamps —
		// same-microsecond inserts would make page 2 empty.
		time.Sleep(35 * time.Millisecond)
	}
	// A foreign order's event must not leak into the filtered feed.
	if _, err := repo.Insert(ctx, notification.Notification{
		ID: uuid.NewString(), OrderID: uuid.NewString(),
		EventType: notification.EventOrderPaid, Text: "чужой заказ",
	}); err != nil {
		t.Fatalf("insert foreign: %v", err)
	}

	page1, next, err := repo.List(ctx, feed.FeedQuery{OrderID: oid, Limit: 2})
	if err != nil || len(page1) != 2 || next == "" {
		t.Fatalf("page 1: (%d items, next %q, %v)", len(page1), next, err)
	}
	for _, n := range page1 {
		if n.OrderID != oid || n.Text == "" {
			t.Fatalf("page 1 item: %+v", n)
		}
	}

	page2, next2, err := repo.List(ctx, feed.FeedQuery{OrderID: oid, Limit: 2, Cursor: next})
	if err != nil || len(page2) != 1 || next2 != "" {
		t.Fatalf("page 2: (%d items, next %q, %v)", len(page2), next2, err)
	}
	if page1[0].ID == page2[0].ID || page1[1].ID == page2[0].ID {
		t.Fatal("cursor pages overlap")
	}

	if _, _, err := repo.List(ctx, feed.FeedQuery{OrderID: oid, Cursor: "not-base64!"}); err == nil {
		t.Fatal("bad cursor must be rejected")
	}
}
