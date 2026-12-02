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
		`INSERT INTO reviews (sku, author, rating, text) VALUES ($1, $2, $3, $4)
		 RETURNING id, created_at`,
		rev.SKU, rev.Author, rev.Rating, rev.Text).Scan(&id, &createdAt)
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

const reviewColumns = `id, sku, author, rating, text, created_at`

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
		if err := rows.Scan(&id, &rev.SKU, &rev.Author, &rev.Rating, &rev.Text, &created); err != nil {
			return nil, "", fmt.Errorf("scan review: %w", err)
		}
		rev.ID, rev.CreatedAt = id.String(), created.UTC().Format(time.RFC3339)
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
