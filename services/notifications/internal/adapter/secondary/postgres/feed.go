// Package postgres is the notifications secondary adapter: the feed store
// with keyset pagination and per-(order, event) deduplication.
package postgres

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/domain/notification"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/usecase/feed"
)

// FeedRepository implements feed.Repository.
type FeedRepository struct {
	pool *pgxpool.Pool
}

func NewFeedRepository(pool *pgxpool.Pool) *FeedRepository {
	return &FeedRepository{pool: pool}
}

func (r *FeedRepository) Insert(ctx context.Context, n notification.Notification) (bool, error) {
	oid, err := uuid.Parse(n.OrderID)
	if err != nil {
		return false, fmt.Errorf("%w: order_id must be a UUID", feed.ErrInvalidQuery)
	}
	nid, err := uuid.Parse(n.ID)
	if err != nil {
		return false, fmt.Errorf("%w: id must be a UUID", feed.ErrInvalidQuery)
	}
	tag, err := r.pool.Exec(ctx,
		`INSERT INTO notifications (id, order_id, event_type, text)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (order_id, event_type) DO NOTHING`,
		nid, oid, n.EventType, n.Text)
	if err != nil {
		return false, fmt.Errorf("insert notification: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *FeedRepository) List(ctx context.Context, q feed.FeedQuery) ([]notification.Notification, string, error) {
	var cursorTime time.Time
	var cursorID uuid.UUID
	if q.Cursor != "" {
		var err error
		cursorTime, cursorID, err = decodeCursor(q.Cursor)
		if err != nil {
			return nil, "", fmt.Errorf("%w: bad page token", feed.ErrInvalidQuery)
		}
	}

	query := `SELECT id, order_id, event_type, text, created_at FROM notifications`
	var conds []string
	var args []any
	if q.OrderID != "" {
		oid, err := uuid.Parse(q.OrderID)
		if err != nil {
			return nil, "", fmt.Errorf("%w: order_id must be a UUID", feed.ErrInvalidQuery)
		}
		args = append(args, oid)
		conds = append(conds, fmt.Sprintf("order_id = $%d", len(args)))
	}
	if q.Cursor != "" {
		args = append(args, cursorTime, cursorID)
		conds = append(conds, fmt.Sprintf("(created_at, id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, q.Limit+1)
	query += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()

	items := make([]notification.Notification, 0, q.Limit)
	var lastCreated time.Time
	var lastID uuid.UUID
	for rows.Next() {
		var n notification.Notification
		var nid, oid uuid.UUID
		var created time.Time
		if err := rows.Scan(&nid, &oid, &n.EventType, &n.Text, &created); err != nil {
			return nil, "", fmt.Errorf("scan notification: %w", err)
		}
		n.ID, n.OrderID, n.CreatedAt = nid.String(), oid.String(), created.UTC().Format(time.RFC3339)
		// The cursor must ride the LAST RETURNED row (limit-th), not the
		// lookahead (limit+1-th) that only detects "more pages exist" —
		// riding the lookahead drops one feed entry at every page boundary
		// (integration suite caught this).
		if len(items) < q.Limit {
			lastCreated, lastID = created, nid
		}
		items = append(items, n)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("list notifications: %w", err)
	}

	var next string
	if len(items) > q.Limit {
		items = items[:q.Limit]
		next = encodeCursor(lastCreated, lastID)
	}
	return items, next, nil
}

// Cursor codec: base64("<unix_nano>|<uuid>"), same scheme as the catalog.
func encodeCursor(createdAt time.Time, id uuid.UUID) string {
	token := strconv.FormatInt(createdAt.UnixNano(), 10) + "|" + id.String()
	return base64.StdEncoding.EncodeToString([]byte(token))
}

func decodeCursor(token string) (time.Time, uuid.UUID, error) {
	raw, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return time.Time{}, uuid.UUID{}, err
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, uuid.UUID{}, errors.New("malformed cursor")
	}
	nanos, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}, uuid.UUID{}, errors.New("malformed cursor timestamp")
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return time.Time{}, uuid.UUID{}, errors.New("malformed cursor id")
	}
	return time.Unix(0, nanos).UTC(), id, nil
}

var _ feed.Repository = (*FeedRepository)(nil)
