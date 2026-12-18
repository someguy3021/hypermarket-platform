// Package postgres is the reviews secondary adapter: incremental rating
// aggregates maintained in the same transaction as the review insert.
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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/reviews/internal/domain/review"
	"github.com/someguy3021/hypermarket-platform/services/reviews/internal/usecase/reviews"
)

// ReviewRepository implements reviews.Repository.
type ReviewRepository struct {
	pool *pgxpool.Pool
}

func NewReviewRepository(pool *pgxpool.Pool) *ReviewRepository {
	return &ReviewRepository{pool: pool}
}

func (r *ReviewRepository) Add(ctx context.Context, rev review.Review) (review.Review, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return review.Review{}, fmt.Errorf("begin add review: %w", err)
	}
	defer tx.Rollback(ctx)

	var (
		id        uuid.UUID
		createdAt time.Time
	)
	err = tx.QueryRow(ctx,
		`INSERT INTO reviews (sku, author, rating, text, user_id) VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, created_at`,
		rev.SKU, rev.Author, rev.Rating, rev.Text, rev.UserID).Scan(&id, &createdAt)
	if err != nil {
		return review.Review{}, fmt.Errorf("insert review: %w", err)
	}
	// Incremental aggregate: running sum + count, updated in the same tx —
	// never a rescan of all reviews.
	if _, err := tx.Exec(ctx,
		`INSERT INTO product_ratings (sku, sum, count) VALUES ($1, $2, 1)
		 ON CONFLICT (sku) DO UPDATE SET sum = product_ratings.sum + $2, count = product_ratings.count + 1`,
		rev.SKU, rev.Rating); err != nil {
		return review.Review{}, fmt.Errorf("update rating aggregate: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return review.Review{}, fmt.Errorf("commit add review: %w", err)
	}

	rev.ID, rev.CreatedAt = id.String(), createdAt.UTC().Format(time.RFC3339)
	return rev, nil
}

const reviewColumns = `id, sku, author, rating, text, created_at, user_id, (
    SELECT count(*) FROM review_votes v WHERE v.review_id = reviews.id
) AS helpful_count, reply_text, replied_at`

func (r *ReviewRepository) List(ctx context.Context, q reviews.ListQuery) ([]review.Review, string, error) {
	var cursorTime time.Time
	var cursorID uuid.UUID
	if q.Cursor != "" {
		var err error
		cursorTime, cursorID, err = decodeCursor(q.Cursor)
		if err != nil {
			return nil, "", fmt.Errorf("%w: bad page token", reviews.ErrInvalidQuery)
		}
	}

	query := `SELECT ` + reviewColumns + ` FROM reviews WHERE sku = $1`
	args := []any{q.SKU}
	if q.Cursor != "" {
		args = append(args, cursorTime, cursorID)
		query += fmt.Sprintf(" AND (created_at, id) < ($%d, $%d)", len(args)-1, len(args))
	}
	args = append(args, q.Limit+1)
	query += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list reviews: %w", err)
	}
	defer rows.Close()

	items := make([]review.Review, 0, q.Limit)
	var lastCreated time.Time
	var lastID uuid.UUID
	for rows.Next() {
		var rev review.Review
		var id uuid.UUID
		var created time.Time
		var userID string
		var helpful int64
		var replyText string
		var repliedAt *time.Time
		if err := rows.Scan(&id, &rev.SKU, &rev.Author, &rev.Rating, &rev.Text, &created, &userID, &helpful, &replyText, &repliedAt); err != nil {
			return nil, "", fmt.Errorf("scan review: %w", err)
		}
		rev.ID, rev.CreatedAt = id.String(), created.UTC().Format(time.RFC3339)
		rev.UserID, rev.HelpfulCount = userID, helpful
		rev.ReplyText = replyText
		if repliedAt != nil {
			rev.RepliedAt = repliedAt.UTC().Format(time.RFC3339)
		}
		items = append(items, rev)
		lastCreated, lastID = created, id
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("list reviews: %w", err)
	}

	var next string
	if len(items) > q.Limit {
		items = items[:q.Limit]
		next = encodeCursor(lastCreated, lastID)
	}
	return items, next, nil
}

// ListAll pages through every review on the platform, newest first — the
// seller cabinet listing (S5). Same keyset cursor as List, no SKU filter.
func (r *ReviewRepository) ListAll(ctx context.Context, cursor string, limit int) ([]review.Review, string, error) {
	var cursorTime time.Time
	var cursorID uuid.UUID
	if cursor != "" {
		var err error
		cursorTime, cursorID, err = decodeCursor(cursor)
		if err != nil {
			return nil, "", fmt.Errorf("%w: bad page token", reviews.ErrInvalidQuery)
		}
	}

	query := `SELECT ` + reviewColumns + ` FROM reviews`
	args := []any{}
	if cursor != "" {
		args = append(args, cursorTime, cursorID)
		query += fmt.Sprintf(" WHERE (created_at, id) < ($%d, $%d)", len(args)-1, len(args))
	}
	args = append(args, limit+1)
	query += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list all reviews: %w", err)
	}
	defer rows.Close()

	items := make([]review.Review, 0, limit)
	var lastCreated time.Time
	var lastID uuid.UUID
	for rows.Next() {
		var rev review.Review
		var id uuid.UUID
		var created time.Time
		var userID string
		var helpful int64
		var replyText string
		var repliedAt *time.Time
		if err := rows.Scan(&id, &rev.SKU, &rev.Author, &rev.Rating, &rev.Text, &created, &userID, &helpful, &replyText, &repliedAt); err != nil {
			return nil, "", fmt.Errorf("scan review: %w", err)
		}
		rev.ID, rev.CreatedAt = id.String(), created.UTC().Format(time.RFC3339)
		rev.UserID, rev.HelpfulCount = userID, helpful
		rev.ReplyText = replyText
		if repliedAt != nil {
			rev.RepliedAt = repliedAt.UTC().Format(time.RFC3339)
		}
		items = append(items, rev)
		lastCreated, lastID = created, id
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("list all reviews: %w", err)
	}

	var next string
	if len(items) > limit {
		items = items[:limit]
		next = encodeCursor(lastCreated, lastID)
	}
	return items, next, nil
}

func (r *ReviewRepository) Rating(ctx context.Context, sku string) (review.Rating, bool, error) {
	var rating review.Rating
	err := r.pool.QueryRow(ctx,
		`SELECT sku, CASE WHEN count > 0 THEN sum::float / count ELSE 0 END, count
		 FROM product_ratings WHERE sku = $1`, sku).
		Scan(&rating.SKU, &rating.Average, &rating.Count)
	if errors.Is(err, pgx.ErrNoRows) {
		return review.Rating{}, false, nil
	}
	if err != nil {
		return review.Rating{}, false, fmt.Errorf("get rating: %w", err)
	}
	return rating, true, nil
}

func (r *ReviewRepository) Ratings(ctx context.Context, skus []string) ([]review.Rating, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT sku, CASE WHEN count > 0 THEN sum::float / count ELSE 0 END, count
		 FROM product_ratings WHERE sku = ANY($1)`, skus)
	if err != nil {
		return nil, fmt.Errorf("get ratings: %w", err)
	}
	defer rows.Close()

	out := make([]review.Rating, 0, len(skus))
	for rows.Next() {
		var rating review.Rating
		if err := rows.Scan(&rating.SKU, &rating.Average, &rating.Count); err != nil {
			return nil, fmt.Errorf("scan rating: %w", err)
		}
		out = append(out, rating)
	}
	return out, rows.Err()
}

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

var _ reviews.Repository = (*ReviewRepository)(nil)

// VoteHelpful implements reviews.Repository: one vote per (review, voter)
// pair — repeats are no-ops. Returns the fresh helpful count.
func (r *ReviewRepository) VoteHelpful(ctx context.Context, reviewID, voter string) (int64, error) {
	rid, err := uuid.Parse(reviewID)
	if err != nil {
		return 0, reviews.ErrInvalidQuery
	}
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO review_votes (review_id, voter) VALUES ($1, $2)
		 ON CONFLICT (review_id, voter) DO NOTHING`, rid, voter); err != nil {
		return 0, fmt.Errorf("vote helpful: %w", err)
	}
	var count int64
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM review_votes WHERE review_id = $1`, rid).Scan(&count); err != nil {
		return 0, fmt.Errorf("vote helpful count: %w", err)
	}
	return count, nil
}

// AddReply implements reviews.Repository: attach the merchant reply and
// stamp the reply time.
func (r *ReviewRepository) AddReply(ctx context.Context, reviewID, replyText string) (review.Review, error) {
	rid, err := uuid.Parse(reviewID)
	if err != nil {
		return review.Review{}, reviews.ErrInvalidQuery
	}
	_, err = r.pool.Exec(ctx,
		`UPDATE reviews SET reply_text = $2, replied_at = now() WHERE id = $1`, rid, replyText)
	if err != nil {
		return review.Review{}, fmt.Errorf("add reply: %w", err)
	}
	var rev review.Review
	var created time.Time
	var repliedAt *time.Time
	err = r.pool.QueryRow(ctx,
		`SELECT sku, author, rating, text, created_at, user_id,
		        COALESCE((SELECT count(*) FROM review_votes v WHERE v.review_id = reviews.id), 0),
		        reply_text, replied_at
		 FROM reviews WHERE id = $1`, rid).
		Scan(&rev.SKU, &rev.Author, &rev.Rating, &rev.Text, &created, &rev.UserID, &rev.HelpfulCount, &rev.ReplyText, &repliedAt)
	if err != nil {
		return review.Review{}, fmt.Errorf("add reply read: %w", err)
	}
	rev.ID = rid.String()
	rev.CreatedAt = created.UTC().Format(time.RFC3339)
	if repliedAt != nil {
		rev.RepliedAt = repliedAt.UTC().Format(time.RFC3339)
	}
	return rev, nil
}
