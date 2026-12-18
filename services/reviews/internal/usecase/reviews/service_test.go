package reviews

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/reviews/internal/domain/review"
)

type fakeRepo struct {
	mu      sync.Mutex
	reviews []review.Review
	sum     map[string]int64
	count   map[string]int64
	nextID  int
	addErr  error
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{sum: map[string]int64{}, count: map[string]int64{}}
}

func (f *fakeRepo) AskQuestion(_ context.Context, q review.Question) (review.Question, error) {
	return q, nil
}

func (f *fakeRepo) Questions(_ context.Context, _ string, _ string, limit int) ([]review.Question, string, error) {
	return make([]review.Question, 0, limit), "", nil
}

func (f *fakeRepo) AllQuestions(_ context.Context, _ string, limit int) ([]review.Question, string, error) {
	return make([]review.Question, 0, limit), "", nil
}

func (f *fakeRepo) AnswerQuestion(_ context.Context, _, answerText string) (review.Question, error) {
	return review.Question{AnswerText: answerText}, nil
}

func (f *fakeRepo) Add(_ context.Context, rev review.Review) (review.Review, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.addErr != nil {
		return review.Review{}, f.addErr
	}
	f.nextID++
	rev.ID = "r-" + string(rune('0'+f.nextID))
	f.reviews = append(f.reviews, rev)
	f.sum[rev.SKU] += int64(rev.Rating)
	f.count[rev.SKU]++
	return rev, nil
}

func (f *fakeRepo) ListAll(_ context.Context, _ string, limit int) ([]review.Review, string, error) {
	items := make([]review.Review, 0, limit)
	return items, "", nil
}

func (f *fakeRepo) List(_ context.Context, q ListQuery) ([]review.Review, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []review.Review
	for _, rev := range f.reviews {
		if rev.SKU == q.SKU {
			out = append(out, rev)
		}
	}
	return out, "", nil
}

func (f *fakeRepo) Rating(_ context.Context, sku string) (review.Rating, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	count, ok := f.count[sku]
	if !ok {
		return review.Rating{}, false, nil
	}
	avg := 0.0
	if count > 0 {
		avg = float64(f.sum[sku]) / float64(count)
	}
	return review.Rating{SKU: sku, Average: avg, Count: int32(count)}, true, nil
}

func (f *fakeRepo) Ratings(_ context.Context, skus []string) ([]review.Rating, error) {
	out := make([]review.Rating, 0, len(skus))
	for _, sku := range skus {
		r, known, _ := f.Rating(context.Background(), sku)
		if known {
			out = append(out, r)
		}

	}
	return out, nil
}

func (f *fakeRepo) VoteHelpful(_ context.Context, _, _ string) (int64, error) {
	return 0, nil
}

func (f *fakeRepo) AddReply(_ context.Context, reviewID, replyText string) (review.Review, error) {
	return review.Review{ID: reviewID, ReplyText: replyText}, nil
}

func TestAddValidatesAndAggregatesIncrementally(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.Add(ctx, review.Review{SKU: "HM-A", Author: "x", Rating: 0}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("rating 0: %v", err)
	}
	if _, err := svc.Add(ctx, review.Review{SKU: "HM-A", Author: "x", Rating: 6}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("rating 6: %v", err)
	}

	if _, err := svc.Add(ctx, review.Review{SKU: "HM-A", Author: "user", Rating: 4}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty text: %v", err)
	}
	for _, r := range []int32{5, 4, 3} {
		if _, err := svc.Add(ctx, review.Review{SKU: "HM-A", Author: "user", Rating: r, Text: "текст"}); err != nil {
			t.Fatalf("add %d: %v", r, err)
		}
	}
	rating, known, err := svc.Rating(ctx, "HM-A")
	if err != nil || !known {
		t.Fatalf("rating: known=%v err=%v", known, err)
	}
	if rating.Count != 3 || rating.Average != 4.0 {
		t.Fatalf("aggregate drifted: %+v (want count=3 avg=4.0)", rating)
	}
}

func TestRatingUnknownSKU(t *testing.T) {
	t.Parallel()

	_, known, err := NewService(newFakeRepo()).Rating(context.Background(), "HM-GHOST")
	if err != nil || known {
		t.Fatalf("known=%v err=%v", known, err)
	}
}

func TestListRequiresSKU(t *testing.T) {
	t.Parallel()

	if _, _, err := NewService(newFakeRepo()).List(context.Background(), ListQuery{}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("want ErrInvalidQuery, got %v", err)
	}
}

func TestListAllClampsLimit(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()

	// Both clamps delegate to the repo: 0 -> default, >200 -> max.
	if _, _, err := svc.ListAll(ctx, "", 0); err != nil {
		t.Fatalf("default limit: %v", err)
	}
	if _, _, err := svc.ListAll(ctx, "", maxAllPageSize+1); err != nil {
		t.Fatalf("oversized limit: %v", err)
	}
}

func TestAskQuestionValidatesInput(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.AskQuestion(ctx, review.Question{SKU: "", Author: "x", Text: "текст"}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty sku: %v", err)
	}
	if _, err := svc.AskQuestion(ctx, review.Question{SKU: "HM-A", Author: "", Text: "текст"}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty author: %v", err)
	}
	if _, err := svc.AskQuestion(ctx, review.Question{SKU: "HM-A", Author: "x", Text: ""}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty text: %v", err)
	}
	if _, err := svc.AskQuestion(ctx, review.Question{SKU: "HM-A", Author: "x", Text: strings.Repeat("я", 1001)}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("oversized text: %v", err)
	}
	q, err := svc.AskQuestion(ctx, review.Question{SKU: "HM-A", Author: "Никита", Text: "Подойдёт ли?", UserID: "u1"})
	if err != nil {
		t.Fatalf("valid question: %v", err)
	}
	if q.SKU != "HM-A" || q.UserID != "u1" {
		t.Fatalf("question drifted: %+v", q)
	}
}

func TestQuestionsRequiresSKUAndClamps(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, _, err := svc.Questions(ctx, "", "", 0); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty sku: %v", err)
	}
	if _, _, err := svc.Questions(ctx, "HM-A", "", 0); err != nil {
		t.Fatalf("default limit: %v", err)
	}
	if _, _, err := svc.Questions(ctx, "HM-A", "", maxPageSize+1); err != nil {
		t.Fatalf("oversized limit: %v", err)
	}
}

func TestAllQuestionsAndAnswerQuestionValidation(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, _, err := svc.AllQuestions(ctx, "", 0); err != nil {
		t.Fatalf("all questions: %v", err)
	}
	if _, err := svc.AnswerQuestion(ctx, "", "ответ"); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty id: %v", err)
	}
	if _, err := svc.AnswerQuestion(ctx, "q-1", ""); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty answer: %v", err)
	}
	q, err := svc.AnswerQuestion(ctx, "q-1", "Штатного хватит для стока")
	if err != nil || q.AnswerText == "" {
		t.Fatalf("valid answer: q=%+v err=%v", q, err)
	}
}

func TestVoteHelpfulValidatesPair(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.VoteHelpful(ctx, "", "voter"); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty review: %v", err)
	}
	if _, err := svc.VoteHelpful(ctx, "r-1", ""); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty voter: %v", err)
	}
}
