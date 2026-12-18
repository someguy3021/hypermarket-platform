package grpcapi

// In-process gRPC tests over bufconn: the real server (service + fake repo)
// serves real client stubs, so the handler-to-proto mapping is exercised
// end to end without a network.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	reviewsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/reviews/v1"
	"github.com/someguy3021/hypermarket-platform/services/reviews/internal/domain/review"
	"github.com/someguy3021/hypermarket-platform/services/reviews/internal/usecase/reviews"
)

type fakeRepo struct {
	mu        sync.Mutex
	reviews   []review.Review
	ratingSum int64
	ratingCnt int64
	questions []review.Question
}

func (f *fakeRepo) Add(_ context.Context, r review.Review) (review.Review, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reviews = append(f.reviews, r)
	f.ratingSum += int64(r.Rating)
	f.ratingCnt++
	r.ID = "r-1"
	return r, nil
}

func (f *fakeRepo) List(_ context.Context, q reviews.ListQuery) ([]review.Review, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.reviews) > q.Limit {
		return f.reviews[:q.Limit], "next", nil
	}
	return f.reviews, "", nil
}

func (f *fakeRepo) ListAll(_ context.Context, _ string, limit int) ([]review.Review, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.reviews) > limit {
		return f.reviews[:limit], "next", nil
	}
	return f.reviews, "", nil
}

func (f *fakeRepo) Rating(_ context.Context, _ string) (review.Rating, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ratingCnt == 0 {
		return review.Rating{}, false, nil
	}
	avg := 0.0
	if f.ratingCnt > 0 {
		avg = float64(f.ratingSum) / float64(f.ratingCnt)
	}
	return review.Rating{Average: avg, Count: int32(f.ratingCnt)}, true, nil
}

func (f *fakeRepo) Ratings(_ context.Context, _ []string) ([]review.Rating, error) { return nil, nil }

func (f *fakeRepo) VoteHelpful(_ context.Context, _, _ string) (int64, error) { return 3, nil }

func (f *fakeRepo) AddReply(_ context.Context, _, answer string) (review.Review, error) {
	return review.Review{ReplyText: answer}, nil
}

func (f *fakeRepo) AskQuestion(_ context.Context, q review.Question) (review.Question, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q.ID = "q-1"
	f.questions = append(f.questions, q)
	return q, nil
}

func (f *fakeRepo) Questions(_ context.Context, _ string, _ string, _ int) ([]review.Question, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.questions, "", nil
}

func (f *fakeRepo) AllQuestions(_ context.Context, _ string, _ int) ([]review.Question, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.questions, "", nil
}

func (f *fakeRepo) AnswerQuestion(_ context.Context, _, answer string) (review.Question, error) {
	return review.Question{AnswerText: answer}, nil
}

func bufconnClient(t *testing.T, svc *reviews.Service) reviewsv1.ReviewsServiceClient {
	t.Helper()

	// mapError needs a logger; a discard handler keeps the test output clean.
	server := grpc.NewServer(grpc.UnknownServiceHandler(func(_ any, _ grpc.ServerStream) error {
		return errors.New("unreachable")
	}))
	reviewsv1.RegisterReviewsServiceServer(server, NewServer(svc, slog.New(slog.NewTextHandler(io.Discard, nil))))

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
	return reviewsv1.NewReviewsServiceClient(conn)
}

func TestBufconnReviewRoundtrip(t *testing.T) {
	repo := &fakeRepo{}
	client := bufconnClient(t, reviews.NewService(repo))
	ctx := context.Background()

	added, err := client.AddReview(ctx, &reviewsv1.AddReviewRequest{
		Sku: "HM-CPU-001", Author: "Владимир", Rating: 4, Text: "Звук тёплый",
	})
	if err != nil {
		t.Fatalf("AddReview: %v", err)
	}
	if added.GetReview().GetRating() != 4 {
		t.Fatalf("added drifted: %v", added.GetReview())
	}

	list, err := client.ListReviews(ctx, &reviewsv1.ListReviewsRequest{Sku: "HM-CPU-001"})
	if err != nil {
		t.Fatalf("ListReviews: %v", err)
	}
	if len(list.GetReviews()) != 1 || list.GetReviews()[0].GetText() != "Звук тёплый" {
		t.Fatalf("list drifted: %v", list.GetReviews())
	}

	rating, err := client.GetRating(ctx, &reviewsv1.GetRatingRequest{Sku: "HM-CPU-001"})
	if err != nil || rating.GetRating().GetAverage() != 4 {
		t.Fatalf("rating: %v %v", rating.GetRating(), err)
	}

	votes, err := client.VoteReviewHelpful(ctx, &reviewsv1.VoteReviewHelpfulRequest{
		ReviewId: "r-1", Voter: "v-1",
	})
	if err != nil || votes.GetHelpfulCount() != 3 {
		t.Fatalf("vote: %v %v", votes.GetHelpfulCount(), err)
	}

	reply, err := client.AddSellerReply(ctx, &reviewsv1.AddSellerReplyRequest{
		ReviewId: "r-1", ReplyText: "Спасибо за отзыв!",
	})
	if err != nil || reply.GetReview().GetReplyText() != "Спасибо за отзыв!" {
		t.Fatalf("reply: %v %v", reply.GetReview(), err)
	}

	all, err := client.ListAllReviews(ctx, &reviewsv1.ListAllReviewsRequest{})
	if err != nil || len(all.GetReviews()) != 1 {
		t.Fatalf("list all: %v %v", all.GetReviews(), err)
	}
}

func TestBufconnQuestionRoundtrip(t *testing.T) {
	repo := &fakeRepo{}
	client := bufconnClient(t, reviews.NewService(repo))
	ctx := context.Background()

	// An invalid question must surface as a mapped error, not a panic.
	if _, err := client.AskQuestion(ctx, &reviewsv1.AskQuestionRequest{Sku: "", Author: "x", Text: "текст"}); err == nil {
		t.Fatal("empty sku must be rejected over the wire")
	}

	q, err := client.AskQuestion(ctx, &reviewsv1.AskQuestionRequest{
		Sku: "HM-CPU-001", Author: "Никита", Text: "Подойдёт ли кулер для разгона?", UserId: "u-1",
	})
	if err != nil {
		t.Fatalf("AskQuestion: %v", err)
	}
	if q.GetQuestion().GetId() == "" || q.GetQuestion().GetSku() != "HM-CPU-001" {
		t.Fatalf("question drifted: %v", q.GetQuestion())
	}

	list, err := client.ListQuestions(ctx, &reviewsv1.ListQuestionsRequest{Sku: "HM-CPU-001"})
	if err != nil || len(list.GetQuestions()) != 1 {
		t.Fatalf("ListQuestions: %v %v", list.GetQuestions(), err)
	}

	all, err := client.ListAllQuestions(ctx, &reviewsv1.ListAllQuestionsRequest{})
	if err != nil || len(all.GetQuestions()) != 1 {
		t.Fatalf("ListAllQuestions: %v %v", all.GetQuestions(), err)
	}

	ans, err := client.AnswerQuestion(ctx, &reviewsv1.AnswerQuestionRequest{
		QuestionId: q.GetQuestion().GetId(), AnswerText: "Берите башню от 120 мм",
	})
	if err != nil || ans.GetQuestion().GetAnswerText() == "" {
		t.Fatalf("AnswerQuestion: %v %v", ans.GetQuestion(), err)
	}
}
