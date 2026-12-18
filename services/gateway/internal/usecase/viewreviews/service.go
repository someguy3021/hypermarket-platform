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

// AddReply attaches the merchant reply to one review (seller S5).
func (s *Service) AddReply(ctx context.Context, reviewID, replyText string) (Review, error) {
	return s.reviews.AddReply(ctx, reviewID, replyText)
}

// AskQuestion validates and posts one buyer question (S5).
func (s *Service) AskQuestion(ctx context.Context, sku, author, text, userID string) (Question, error) {
	ctx, done := obs.Span(ctx, "viewreviews.AskQuestion")
	defer done()

	if sku == "" {
		return Question{}, fmt.Errorf("%w: sku is required", ErrInvalidReview)
	}
	if strings.TrimSpace(text) == "" {
		return Question{}, fmt.Errorf("%w: text is required", ErrInvalidReview)
	}
	author = strings.TrimSpace(author)
	if author == "" {
		author = "Покупатель"
	}
	return s.reviews.AskQuestion(ctx, sku, author, text, userID)
}

// Questions returns one page of the SKU's Q&A (S5).
func (s *Service) Questions(ctx context.Context, sku, cursor string, limit int) (QuestionPage, error) {
	return s.reviews.Questions(ctx, sku, cursor, limit)
}

// AllQuestions pages through every question (seller cabinet, S5).
func (s *Service) AllQuestions(ctx context.Context, cursor string, limit int) (QuestionPage, error) {
	return s.reviews.AllQuestions(ctx, cursor, limit)
}

// AnswerQuestion attaches the merchant answer to one question (S5).
func (s *Service) AnswerQuestion(ctx context.Context, questionID, answerText string) (Question, error) {
	return s.reviews.AnswerQuestion(ctx, questionID, answerText)
}

// ListAll pages through every review on the platform — the seller cabinet
// store-wide listing (S5).
func (s *Service) ListAll(ctx context.Context, cursor string, limit int) (ReviewPage, error) {
	ctx, done := obs.Span(ctx, "viewreviews.ListAll")
	defer done()

	return s.reviews.ListAllReviews(ctx, cursor, limit)
}
