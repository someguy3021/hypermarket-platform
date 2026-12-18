// Package grpcapi is the reviews primary adapter: hm.reviews.v1 gRPC.
package grpcapi

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	reviewsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/reviews/v1"
	"github.com/someguy3021/hypermarket-platform/services/reviews/internal/domain/review"
	"github.com/someguy3021/hypermarket-platform/services/reviews/internal/usecase/reviews"
)

// Server implements reviewsv1.ReviewsServiceServer.
type Server struct {
	reviewsv1.UnimplementedReviewsServiceServer
	svc *reviews.Service
	log *slog.Logger
}

func NewServer(svc *reviews.Service, log *slog.Logger) *Server {
	return &Server{svc: svc, log: log}
}

func (s *Server) AddReview(ctx context.Context, req *reviewsv1.AddReviewRequest) (*reviewsv1.AddReviewResponse, error) {
	rev, err := s.svc.Add(ctx, review.Review{
		SKU:    req.GetSku(),
		Author: req.GetAuthor(),
		Rating: req.GetRating(),
		Text:   req.GetText(),
		UserID: req.GetUserId(),
	})
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &reviewsv1.AddReviewResponse{Review: toProto(rev)}, nil
}

func (s *Server) ListReviews(ctx context.Context, req *reviewsv1.ListReviewsRequest) (*reviewsv1.ListReviewsResponse, error) {
	items, next, err := s.svc.List(ctx, reviews.ListQuery{
		SKU:    req.GetSku(),
		Cursor: req.GetPageToken(),
		Limit:  int(req.GetPageSize()),
	})
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := &reviewsv1.ListReviewsResponse{NextPageToken: next}
	for _, rev := range items {
		out.Reviews = append(out.Reviews, toProto(rev))
	}
	return out, nil
}

func (s *Server) GetRating(ctx context.Context, req *reviewsv1.GetRatingRequest) (*reviewsv1.GetRatingResponse, error) {
	rating, known, err := s.svc.Rating(ctx, req.GetSku())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	if !known {
		return &reviewsv1.GetRatingResponse{}, nil
	}
	return &reviewsv1.GetRatingResponse{Rating: toProtoRating(rating)}, nil
}

func (s *Server) GetRatings(ctx context.Context, req *reviewsv1.GetRatingsRequest) (*reviewsv1.GetRatingsResponse, error) {
	ratings, err := s.svc.Ratings(ctx, req.GetSkus())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := &reviewsv1.GetRatingsResponse{}
	for _, rating := range ratings {
		out.Ratings = append(out.Ratings, toProtoRating(rating))
	}
	return out, nil
}

// VoteReviewHelpful registers one helpful vote per voter per review.
// AddSellerReply attaches a merchant reply to one review (seller S5).
func (s *Server) AskQuestion(ctx context.Context, req *reviewsv1.AskQuestionRequest) (*reviewsv1.AskQuestionResponse, error) {
	q, err := s.svc.AskQuestion(ctx, review.Question{
		SKU:    req.GetSku(),
		Author: req.GetAuthor(),
		Text:   req.GetText(),
		UserID: req.GetUserId(),
	})
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &reviewsv1.AskQuestionResponse{Question: toProtoQuestion(q)}, nil
}

func (s *Server) ListQuestions(ctx context.Context, req *reviewsv1.ListQuestionsRequest) (*reviewsv1.ListQuestionsResponse, error) {
	items, next, err := s.svc.Questions(ctx, req.GetSku(), req.GetPageToken(), int(req.GetPageSize()))
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := &reviewsv1.ListQuestionsResponse{NextPageToken: next}
	for _, q := range items {
		out.Questions = append(out.Questions, toProtoQuestion(q))
	}
	return out, nil
}

func (s *Server) ListAllQuestions(ctx context.Context, req *reviewsv1.ListAllQuestionsRequest) (*reviewsv1.ListAllQuestionsResponse, error) {
	items, next, err := s.svc.AllQuestions(ctx, req.GetPageToken(), int(req.GetPageSize()))
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := &reviewsv1.ListAllQuestionsResponse{NextPageToken: next}
	for _, q := range items {
		out.Questions = append(out.Questions, toProtoQuestion(q))
	}
	return out, nil
}

func (s *Server) AnswerQuestion(ctx context.Context, req *reviewsv1.AnswerQuestionRequest) (*reviewsv1.AnswerQuestionResponse, error) {
	q, err := s.svc.AnswerQuestion(ctx, req.GetQuestionId(), req.GetAnswerText())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &reviewsv1.AnswerQuestionResponse{Question: toProtoQuestion(q)}, nil
}

func (s *Server) ListAllReviews(ctx context.Context, req *reviewsv1.ListAllReviewsRequest) (*reviewsv1.ListAllReviewsResponse, error) {
	items, next, err := s.svc.ListAll(ctx, req.GetPageToken(), int(req.GetPageSize()))
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := &reviewsv1.ListAllReviewsResponse{NextPageToken: next}
	for _, rev := range items {
		out.Reviews = append(out.Reviews, toProto(rev))
	}
	return out, nil
}

func (s *Server) AddSellerReply(ctx context.Context, req *reviewsv1.AddSellerReplyRequest) (*reviewsv1.AddSellerReplyResponse, error) {
	rev, err := s.svc.AddReply(ctx, req.GetReviewId(), req.GetReplyText())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &reviewsv1.AddSellerReplyResponse{Review: toProto(rev)}, nil
}

func (s *Server) VoteReviewHelpful(ctx context.Context, req *reviewsv1.VoteReviewHelpfulRequest) (*reviewsv1.VoteReviewHelpfulResponse, error) {
	count, err := s.svc.VoteHelpful(ctx, req.GetReviewId(), req.GetVoter())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &reviewsv1.VoteReviewHelpfulResponse{HelpfulCount: count}, nil
}

func toProtoQuestion(q review.Question) *reviewsv1.Question {
	return &reviewsv1.Question{
		Id:         q.ID,
		Sku:        q.SKU,
		Author:     q.Author,
		Text:       q.Text,
		AnswerText: q.AnswerText,
		AnsweredAt: q.AnsweredAt,
		CreatedAt:  q.CreatedAt,
	}
}

func toProto(r review.Review) *reviewsv1.Review {
	return &reviewsv1.Review{
		Id:        r.ID,
		Sku:       r.SKU,
		Author:    r.Author,
		Rating:    r.Rating,
		Text:      r.Text,
		CreatedAt: r.CreatedAt,
		// Verified buyer: the review carries the author's identity (injected
		// by the gateway from the JWT at create time).
		VerifiedBuyer: r.UserID != "",
		HelpfulCount:  r.HelpfulCount,
		ReplyText:     r.ReplyText,
		RepliedAt:     r.RepliedAt,
	}
}

func toProtoRating(r review.Rating) *reviewsv1.ProductRating {
	return &reviewsv1.ProductRating{Sku: r.SKU, Average: r.Average, Count: r.Count}
}

func mapError(log *slog.Logger, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, review.ErrNotFound):
		return status.Error(codes.NotFound, "not found")
	case errors.Is(err, review.ErrInvalid), errors.Is(err, reviews.ErrInvalidQuery):
		return status.Error(codes.InvalidArgument, "invalid request")
	default:
		log.Error("internal error", "error", err)
		return status.Error(codes.Internal, "internal error")
	}
}
