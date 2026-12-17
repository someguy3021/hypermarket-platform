package viewreviews

import (
	"context"
	"fmt"
	"strings"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
)

// Service orchestrates review use cases.
type Service struct {
	reviews ReviewsPort
}

func NewService(reviews ReviewsPort) *Service {
	return &Service{reviews: reviews}
}

// List returns one page of reviews for the product's SKU.
func (s *Service) List(ctx context.Context, sku, cursor string, limit int) (ReviewPage, error) {
	ctx, done := obs.Span(ctx, "viewreviews.List")
	defer done()

	if sku == "" {
		return ReviewPage{}, fmt.Errorf("%w: sku is required", ErrInvalidReview)
	}
	return s.reviews.ListReviews(ctx, sku, cursor, limit)
}

// Rating returns the aggregate rating of the product's SKU.
func (s *Service) Rating(ctx context.Context, sku string) (Rating, error) {
	ctx, done := obs.Span(ctx, "viewreviews.Rating")
	defer done()

	if sku == "" {
		return Rating{}, fmt.Errorf("%w: sku is required", ErrInvalidReview)
	}
	return s.reviews.Rating(ctx, sku)
}

// Add validates and stores one review. The author name is storefront input
// (demo surface — the identity-bound author arrives with the auth stage);
// rating is 1..5, text is required.
func (s *Service) Add(ctx context.Context, sku, author string, rating int32, text string, userID string) (Review, error) {
	ctx, done := obs.Span(ctx, "viewreviews.Add")
	defer done()

	if sku == "" {
		return Review{}, fmt.Errorf("%w: sku is required", ErrInvalidReview)
	}
	if rating < 1 || rating > 5 {
		return Review{}, fmt.Errorf("%w: rating must be 1..5", ErrInvalidReview)
	}
	if strings.TrimSpace(text) == "" {
		return Review{}, fmt.Errorf("%w: text is required", ErrInvalidReview)
	}
	author = strings.TrimSpace(author)
	if author == "" {
		author = "Гость"
	}
	if len([]rune(author)) > 60 {
		return Review{}, fmt.Errorf("%w: author is too long", ErrInvalidReview)
	}
	if len([]rune(text)) > 2000 {
		return Review{}, fmt.Errorf("%w: text is too long", ErrInvalidReview)
	}
	return s.reviews.AddReview(ctx, sku, author, rating, text, userID)
}

// VoteHelpful registers one "helpful" vote.
func (s *Service) VoteHelpful(ctx context.Context, reviewID, voter string) (int64, error) {
	return s.reviews.VoteHelpful(ctx, reviewID, voter)
}
