// Package reviewsgrpc implements viewreviews.ReviewsPort over
// hm.reviews.v1.
package reviewsgrpc

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	reviewsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/reviews/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewreviews"
)

// Client implements viewreviews.ReviewsPort.
type Client struct {
	reviews reviewsv1.ReviewsServiceClient
	timeout time.Duration
}

func New(conn *grpc.ClientConn, timeout time.Duration) *Client {
	return &Client{reviews: reviewsv1.NewReviewsServiceClient(conn), timeout: timeout}
}

// ListReviews returns one page of a product's reviews, newest first.
func (c *Client) ListReviews(
	ctx context.Context, sku, cursor string, limit int,
) (viewreviews.ReviewPage, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.reviews.ListReviews(ctx, &reviewsv1.ListReviewsRequest{
		Sku:        sku,
		PageSize:   int32(limit),
		PageToken:  cursor,
	})
	if err != nil {
		return viewreviews.ReviewPage{}, fmt.Errorf("reviewsgrpc: list: %w", err)
	}
	page := viewreviews.ReviewPage{NextCursor: resp.GetNextPageToken()}
	for _, r := range resp.GetReviews() {
		page.Reviews = append(page.Reviews, toView(r))
	}
	return page, nil
}

// ListAllReviews pages through every review, newest first (seller S5).
func (c *Client) ListAllReviews(ctx context.Context, cursor string, limit int) (viewreviews.ReviewPage, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.reviews.ListAllReviews(ctx, &reviewsv1.ListAllReviewsRequest{
		PageSize:  int32(limit),
		PageToken: cursor,
	})
	if err != nil {
		return viewreviews.ReviewPage{}, fmt.Errorf("reviewsgrpc: list all: %w", err)
	}
	page := viewreviews.ReviewPage{NextCursor: resp.GetNextPageToken()}
	for _, r := range resp.GetReviews() {
		page.Reviews = append(page.Reviews, toView(r))
	}
	return page, nil
}

// Rating returns the aggregate (average, count) for one SKU.
func (c *Client) Rating(ctx context.Context, sku string) (viewreviews.Rating, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.reviews.GetRating(ctx, &reviewsv1.GetRatingRequest{Sku: sku})
	if err != nil {
		return viewreviews.Rating{}, fmt.Errorf("reviewsgrpc: rating: %w", err)
	}
	r := resp.GetRating()
	return viewreviews.Rating{Average: r.GetAverage(), Count: int(r.GetCount())}, nil
}

// AddReview stores one review and returns it as stored.
func (c *Client) AddReview(
	ctx context.Context, sku, author string, rating int32, text string, userID string,
) (viewreviews.Review, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.reviews.AddReview(ctx, &reviewsv1.AddReviewRequest{
		Sku: sku, Author: author, Rating: rating, Text: text, UserId: userID,
	})
	if err != nil {
		if status.Code(err) == codes.InvalidArgument {
			return viewreviews.Review{}, viewreviews.ErrInvalidReview
		}
		return viewreviews.Review{}, fmt.Errorf("reviewsgrpc: add: %w", err)
	}
	return toView(resp.GetReview()), nil
}

func toView(r *reviewsv1.Review) viewreviews.Review {
	if r == nil {
		return viewreviews.Review{}
	}
	return viewreviews.Review{
		ID:        r.GetId(),
		SKU:       r.GetSku(),
		Author:    r.GetAuthor(),
		Rating:    int(r.GetRating()),
		Text:      r.GetText(),
		CreatedAt: r.GetCreatedAt(),

		VerifiedBuyer: r.GetVerifiedBuyer(),
		HelpfulCount:  r.GetHelpfulCount(),
		ReplyText:     r.GetReplyText(),
		RepliedAt:     r.GetRepliedAt(),
	}
}

// VoteHelpful registers one "helpful" vote per voter per review.
func (c *Client) VoteHelpful(ctx context.Context, reviewID, voter string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.reviews.VoteReviewHelpful(ctx, &reviewsv1.VoteReviewHelpfulRequest{
		ReviewId: reviewID, Voter: voter,
	})
	if err != nil {
		return 0, fmt.Errorf("reviewsgrpc: vote: %w", err)
	}
	return resp.GetHelpfulCount(), nil
}

// AddReply attaches the merchant reply to one review (seller S5).
func (c *Client) AddReply(ctx context.Context, reviewID, replyText string) (viewreviews.Review, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.reviews.AddSellerReply(ctx, &reviewsv1.AddSellerReplyRequest{
		ReviewId: reviewID, ReplyText: replyText,
	})
	if err != nil {
		return viewreviews.Review{}, fmt.Errorf("reviewsgrpc: add reply: %w", err)
	}
	return toView(resp.GetReview()), nil
}
