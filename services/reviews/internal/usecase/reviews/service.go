// Package reviews is the reviews application layer: adding reviews and
// serving lists/ratings. Aggregation is incremental (running sum + count
// in the same transaction as the insert) — the adapter owns the exact SQL.
package reviews

import (
	"context"
	"errors"
	"fmt"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/services/reviews/internal/domain/review"
)

// ErrInvalidQuery signals malformed requests.
var ErrInvalidQuery = errors.New("reviews: invalid query")

// ListQuery is a keyset-paginated review list for one SKU.
type ListQuery struct {
	SKU    string
	Cursor string
	Limit  int
}

// Repository is the driven port.
type Repository interface {
	// Add inserts the review and updates the running aggregate atomically.
	Add(ctx context.Context, r review.Review) (review.Review, error)
	List(ctx context.Context, q ListQuery) ([]review.Review, string, error)
	Rating(ctx context.Context, sku string) (review.Rating, bool, error)
	Ratings(ctx context.Context, skus []string) ([]review.Rating, error)
	// VoteHelpful registers one "helpful" vote per voter per review and
	// returns the fresh count.
	VoteHelpful(ctx context.Context, reviewID, voter string) (int64, error)
}

const (
	defaultPageSize = 20
	maxPageSize     = 50
)

// Service orchestrates reviews use cases.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Add stores one review.
func (s *Service) Add(ctx context.Context, r review.Review) (review.Review, error) {
	ctx, done := obs.Span(ctx, "reviews.Add")
	defer done()

	if err := review.Validate(r.SKU, r.Author, r.Rating, r.Text); err != nil {
		return review.Review{}, fmt.Errorf("%w: %v", ErrInvalidQuery, err)
	}
	return s.repo.Add(ctx, r)
}

// List returns one page of reviews for a SKU.
func (s *Service) List(ctx context.Context, q ListQuery) ([]review.Review, string, error) {
	ctx, done := obs.Span(ctx, "reviews.List")
	defer done()

	if q.SKU == "" {
		return nil, "", fmt.Errorf("%w: sku is required", ErrInvalidQuery)
	}
	if q.Limit <= 0 {
		q.Limit = defaultPageSize
	}
	if q.Limit > maxPageSize {
		q.Limit = maxPageSize
	}
	return s.repo.List(ctx, q)
}

// VoteHelpful registers one "helpful" vote.
func (s *Service) VoteHelpful(ctx context.Context, reviewID, voter string) (int64, error) {
	ctx, done := obs.Span(ctx, "reviews.VoteHelpful")
	defer done()

	if reviewID == "" || voter == "" {
		return 0, fmt.Errorf("%w: review_id and voter are required", ErrInvalidQuery)
	}
	return s.repo.VoteHelpful(ctx, reviewID, voter)
}

// Rating returns the aggregate for one SKU (known=false when none).
func (s *Service) Rating(ctx context.Context, sku string) (review.Rating, bool, error) {
	if sku == "" {
		return review.Rating{}, false, fmt.Errorf("%w: sku is required", ErrInvalidQuery)
	}
	return s.repo.Rating(ctx, sku)
}

// Ratings returns aggregates for many SKUs (order preserved).
func (s *Service) Ratings(ctx context.Context, skus []string) ([]review.Rating, error) {
	if len(skus) == 0 {
		return nil, fmt.Errorf("%w: skus are required", ErrInvalidQuery)
	}
	return s.repo.Ratings(ctx, skus)
}
