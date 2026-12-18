// Package viewreviews is the gateway's application layer for product
// reviews: list, aggregate rating and add. Reviews are attached to SKUs —
// the storefront renders them on the product card.
package viewreviews

import (
	"context"
	"errors"
)

// ErrInvalidReview signals a malformed review (rating out of range, empty
// text, unknown SKU).
var ErrInvalidReview = errors.New("viewreviews: invalid review")

// Review is one customer review as displayed on the product card.
type Review struct {
	ID        string
	SKU       string
	Author    string
	Rating    int
	Text      string
	CreatedAt string
	// Phase E: identity-bound author (verified buyer) and helpful votes.
	VerifiedBuyer bool
	HelpfulCount  int64
	// Phase S5: merchant reply.
	ReplyText string
	RepliedAt string
}

// Question is one buyer Q&A entry (S5): the merchant answers once.
type Question struct {
	ID         string
	SKU        string
	Author     string
	Text       string
	AnswerText string
	AnsweredAt string
	CreatedAt  string
}

// QuestionPage is one keyset page of questions.
type QuestionPage struct {
	Questions  []Question
	NextCursor string
}

// Rating is the aggregate of one product's reviews.
type Rating struct {
	Average float64
	Count   int
}

// ReviewPage is one page of reviews with the keyset cursor.
type ReviewPage struct {
	Reviews    []Review
	NextCursor string
}

// ReviewsPort is the driven port for the reviews service.
type ReviewsPort interface {
	ListReviews(ctx context.Context, sku, cursor string, limit int) (ReviewPage, error)
	Rating(ctx context.Context, sku string) (Rating, error)
	AddReview(ctx context.Context, sku, author string, rating int32, text string, userID string) (Review, error)
	// VoteHelpful registers one "helpful" vote per voter per review.
	VoteHelpful(ctx context.Context, reviewID, voter string) (int64, error)
	// AddReply attaches the merchant reply to one review (seller S5).
	AddReply(ctx context.Context, reviewID, replyText string) (Review, error)
	// ListAllReviews pages through every review, newest first (seller S5).
	ListAllReviews(ctx context.Context, cursor string, limit int) (ReviewPage, error)
	// Buyer Q&A (S5).
	AskQuestion(ctx context.Context, sku, author, text, userID string) (Question, error)
	Questions(ctx context.Context, sku, cursor string, limit int) (QuestionPage, error)
	AllQuestions(ctx context.Context, cursor string, limit int) (QuestionPage, error)
	AnswerQuestion(ctx context.Context, questionID, answerText string) (Question, error)
}
