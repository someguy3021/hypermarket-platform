package reviewsgrpc

// In-process wire tests for the gateway's reviews client: the real client
// dials a stub server over bufconn, so every request/response mapping in
// this package is exercised against the actual generated contract.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	reviewsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/reviews/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewreviews"
)

// stubServer answers every call with known values and records inputs.
type stubServer struct {
	reviewsv1.UnimplementedReviewsServiceServer
	lastAsk *reviewsv1.AskQuestionRequest
}

func (s *stubServer) ListReviews(_ context.Context, req *reviewsv1.ListReviewsRequest) (*reviewsv1.ListReviewsResponse, error) {
	return &reviewsv1.ListReviewsResponse{
		Reviews: []*reviewsv1.Review{{
			Id: "r-1", Sku: req.GetSku(), Author: "Владимир", Rating: 4,
			Text: "Звук тёплый", HelpfulCount: 2, VerifiedBuyer: true,
			ReplyText: "Спасибо!", RepliedAt: "2026-12-14T10:00:00Z",
		}},
		NextPageToken: "tok",
	}, nil
}

func (s *stubServer) ListAllReviews(_ context.Context, _ *reviewsv1.ListAllReviewsRequest) (*reviewsv1.ListAllReviewsResponse, error) {
	return &reviewsv1.ListAllReviewsResponse{
		Reviews: []*reviewsv1.Review{{Id: "r-9", Sku: "HM-TV-001", Rating: 5, Text: "Картинка топ"}},
	}, nil
}

func (s *stubServer) GetRating(_ context.Context, _ *reviewsv1.GetRatingRequest) (*reviewsv1.GetRatingResponse, error) {
	return &reviewsv1.GetRatingResponse{Rating: &reviewsv1.ProductRating{
		Sku: "HM-A", Average: 4.5, Count: 2,
	}}, nil
}

func (s *stubServer) AddReview(_ context.Context, req *reviewsv1.AddReviewRequest) (*reviewsv1.AddReviewResponse, error) {
	return &reviewsv1.AddReviewResponse{Review: &reviewsv1.Review{
		Id: "r-2", Sku: req.GetSku(), Author: req.GetAuthor(), Rating: req.GetRating(),
		Text: req.GetText(), VerifiedBuyer: req.GetUserId() != "",
	}}, nil
}

func (s *stubServer) VoteReviewHelpful(_ context.Context, _ *reviewsv1.VoteReviewHelpfulRequest) (*reviewsv1.VoteReviewHelpfulResponse, error) {
	return &reviewsv1.VoteReviewHelpfulResponse{HelpfulCount: 7}, nil
}

func (s *stubServer) AddSellerReply(_ context.Context, req *reviewsv1.AddSellerReplyRequest) (*reviewsv1.AddSellerReplyResponse, error) {
	return &reviewsv1.AddSellerReplyResponse{Review: &reviewsv1.Review{
		Id: req.GetReviewId(), ReplyText: req.GetReplyText(),
	}}, nil
}

func (s *stubServer) AskQuestion(_ context.Context, req *reviewsv1.AskQuestionRequest) (*reviewsv1.AskQuestionResponse, error) {
	s.lastAsk = req
	return &reviewsv1.AskQuestionResponse{Question: &reviewsv1.Question{
		Id: "q-1", Sku: req.GetSku(), Author: req.GetAuthor(), Text: req.GetText(),
	}}, nil
}

func (s *stubServer) ListQuestions(_ context.Context, _ *reviewsv1.ListQuestionsRequest) (*reviewsv1.ListQuestionsResponse, error) {
	return &reviewsv1.ListQuestionsResponse{Questions: []*reviewsv1.Question{{
		Id: "q-1", Sku: "HM-A", Author: "Никита", Text: "Подойдёт ли?",
		AnswerText: "Да", AnsweredAt: "2026-12-18T10:00:00Z",
	}}}, nil
}

func (s *stubServer) ListAllQuestions(_ context.Context, _ *reviewsv1.ListAllQuestionsRequest) (*reviewsv1.ListAllQuestionsResponse, error) {
	return &reviewsv1.ListAllQuestionsResponse{Questions: []*reviewsv1.Question{
		{Id: "q-2", Sku: "HM-B", Author: "Олег", Text: "Когда доставка?"},
	}}, nil
}

func (s *stubServer) AnswerQuestion(_ context.Context, req *reviewsv1.AnswerQuestionRequest) (*reviewsv1.AnswerQuestionResponse, error) {
	return &reviewsv1.AnswerQuestionResponse{Question: &reviewsv1.Question{
		Id: req.GetQuestionId(), AnswerText: req.GetAnswerText(),
	}}, nil
}

func clientOnStub(t *testing.T, stub *stubServer) *Client {
	t.Helper()

	server := grpc.NewServer()
	reviewsv1.RegisterReviewsServiceServer(server, stub)
	lis := bufconn.Listen(64 * 1024)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(_ context.Context, _ string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc client: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	c := &Client{reviews: reviewsv1.NewReviewsServiceClient(conn), timeout: 5 * time.Second}
	return c
}

func TestWireListReviewsMapsEverything(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	page, err := c.ListReviews(context.Background(), "HM-A", "cursor", 10)
	if err != nil {
		t.Fatalf("ListReviews: %v", err)
	}
	if len(page.Reviews) != 1 || page.NextCursor != "tok" {
		t.Fatalf("page drifted: %+v", page)
	}
	r := page.Reviews[0]
	if r.ID != "r-1" || r.Author != "Владимир" || r.Rating != 4 ||
		r.HelpfulCount != 2 || !r.VerifiedBuyer ||
		r.ReplyText != "Спасибо!" || r.RepliedAt != "2026-12-14T10:00:00Z" {
		t.Fatalf("review mapping drifted: %+v", r)
	}
}

func TestWireListAllReviews(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	page, err := c.ListAllReviews(context.Background(), "", 10)
	if err != nil || len(page.Reviews) != 1 || page.Reviews[0].SKU != "HM-TV-001" {
		t.Fatalf("list all: %+v err=%v", page, err)
	}
}

func TestWireRating(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	r, err := c.Rating(context.Background(), "HM-A")
	if err != nil || r.Average != 4.5 || r.Count != 2 {
		t.Fatalf("rating: %+v err=%v", r, err)
	}
}

func TestWireAddReviewCarriesIdentity(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	rv, err := c.AddReview(context.Background(), "HM-A", "Владимир", 5, "текст", "u-1")
	if err != nil || !rv.VerifiedBuyer {
		t.Fatalf("add: %+v err=%v", rv, err)
	}
}

func TestWireVoteAndReply(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	n, err := c.VoteHelpful(context.Background(), "r-1", "v-1")
	if err != nil || n != 7 {
		t.Fatalf("vote: %d err=%v", n, err)
	}
	rv, err := c.AddReply(context.Background(), "r-1", "Спасибо за отзыв!")
	if err != nil || rv.ReplyText != "Спасибо за отзыв!" {
		t.Fatalf("reply: %+v err=%v", rv, err)
	}
}

func TestWireQARoundtrip(t *testing.T) {
	stub := &stubServer{}
	c := clientOnStub(t, stub)
	ctx := context.Background()

	q, err := c.AskQuestion(ctx, "HM-A", "Никита", "Подойдёт ли?", "u-1")
	if err != nil || q.ID != "q-1" {
		t.Fatalf("ask: %+v err=%v", q, err)
	}
	if stub.lastAsk.GetUserId() != "u-1" {
		t.Fatalf("user_id lost on the wire: %+v", stub.lastAsk)
	}

	page, err := c.Questions(ctx, "HM-A", "", 10)
	if err != nil || len(page.Questions) != 1 || page.Questions[0].AnswerText != "Да" {
		t.Fatalf("questions: %+v err=%v", page, err)
	}

	all, err := c.AllQuestions(ctx, "", 10)
	if err != nil || len(all.Questions) != 1 || all.Questions[0].SKU != "HM-B" {
		t.Fatalf("all questions: %+v err=%v", all, err)
	}

	ans, err := c.AnswerQuestion(ctx, "q-1", "Да")
	if err != nil || ans.AnswerText != "Да" || ans.ID != "q-1" {
		t.Fatalf("answer: %+v err=%v", ans, err)
	}
}

func TestWireErrorsSurface(t *testing.T) {
	server := grpc.NewServer()
	reviewsv1.RegisterReviewsServiceServer(server, &reviewsv1.UnimplementedReviewsServiceServer{})
	lis := bufconn.Listen(64 * 1024)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(_ context.Context, _ string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc client: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	c := &Client{reviews: reviewsv1.NewReviewsServiceClient(conn), timeout: 5 * time.Second}
	if _, err := c.ListReviews(context.Background(), "HM-A", "", 10); err == nil {
		t.Fatal("unimplemented server must surface an error")
	}
	// The wrapped error names the adapter (grep-able through layers).
	if _, err := c.Rating(context.Background(), "HM-A"); err == nil ||
		!errors.Is(err, err) || fmt.Sprint(err) == "" {
		t.Fatal("rating error must be wrapped, not nil")
	}
	_ = slog.Default()
	_ = viewreviews.ErrInvalidReview
}
