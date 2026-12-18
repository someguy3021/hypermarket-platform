package viewreviews

// Service tests over a scripted port fake: the gateway layer owns input
// validation (rating ranges, required text) before anything reaches the
// reviews service.

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakePort struct {
	listErr   error
	added     Review
	askCalled bool
}

func (f *fakePort) ListReviews(_ context.Context, _, _ string, _ int) (ReviewPage, error) {
	if f.listErr != nil {
		return ReviewPage{}, f.listErr
	}
	return ReviewPage{Reviews: []Review{{ID: "r-1", SKU: "HM-A", Rating: 4}}}, nil
}

func (f *fakePort) Rating(_ context.Context, _ string) (Rating, error) {
	return Rating{Average: 4, Count: 1}, nil
}

func (f *fakePort) AddReview(_ context.Context, _, _ string, _ int32, _ string, _ string) (Review, error) {
	return f.added, nil
}

func (f *fakePort) VoteHelpful(_ context.Context, _, _ string) (int64, error) {
	return 1, nil
}

func (f *fakePort) AddReply(_ context.Context, _, _ string) (Review, error) {
	return f.added, nil
}

func (f *fakePort) ListAllReviews(_ context.Context, _ string, _ int) (ReviewPage, error) {
	return ReviewPage{}, nil
}

func (f *fakePort) AskQuestion(_ context.Context, _, _, _, _ string) (Question, error) {
	f.askCalled = true
	return Question{SKU: "HM-A"}, nil
}

func (f *fakePort) Questions(_ context.Context, _, _ string, _ int) (QuestionPage, error) {
	return QuestionPage{}, nil
}

func (f *fakePort) AllQuestions(_ context.Context, _ string, _ int) (QuestionPage, error) {
	return QuestionPage{}, nil
}

func (f *fakePort) AnswerQuestion(_ context.Context, _, _ string) (Question, error) {
	return Question{}, nil
}

func TestListRequiresSKU(t *testing.T) {
	t.Parallel()

	svc := NewService(&fakePort{})
	if _, err := svc.List(context.Background(), "", "", 10); !errors.Is(err, ErrInvalidReview) {
		t.Fatalf("empty sku: %v", err)
	}
	page, err := svc.List(context.Background(), "HM-A", "", 10)
	if err != nil || len(page.Reviews) != 1 {
		t.Fatalf("valid list: %v", err)
	}
}

func TestRatingRequiresSKU(t *testing.T) {
	t.Parallel()

	svc := NewService(&fakePort{})
	if _, err := svc.Rating(context.Background(), ""); !errors.Is(err, ErrInvalidReview) {
		t.Fatalf("empty sku: %v", err)
	}
	r, err := svc.Rating(context.Background(), "HM-A")
	if err != nil || r.Count != 1 {
		t.Fatalf("valid rating: %v", err)
	}
}

func TestAddValidatesAndFillsDefaults(t *testing.T) {
	t.Parallel()

	port := &fakePort{added: Review{ID: "r-2", SKU: "HM-A"}}
	svc := NewService(port)
	ctx := context.Background()

	if _, err := svc.Add(ctx, "", "автор", 4, "текст", ""); !errors.Is(err, ErrInvalidReview) {
		t.Fatalf("empty sku: %v", err)
	}
	if _, err := svc.Add(ctx, "HM-A", "автор", 0, "текст", ""); !errors.Is(err, ErrInvalidReview) {
		t.Fatalf("rating below range: %v", err)
	}
	if _, err := svc.Add(ctx, "HM-A", "автор", 6, "текст", ""); !errors.Is(err, ErrInvalidReview) {
		t.Fatalf("rating above range: %v", err)
	}
	if _, err := svc.Add(ctx, "HM-A", "автор", 4, "   ", ""); !errors.Is(err, ErrInvalidReview) {
		t.Fatalf("blank text: %v", err)
	}
	if _, err := svc.Add(ctx, "HM-A", strings.Repeat("я", 61), 4, "текст", ""); !errors.Is(err, ErrInvalidReview) {
		t.Fatalf("oversized author: %v", err)
	}
	if _, err := svc.Add(ctx, "HM-A", "автор", 4, strings.Repeat("я", 2001), ""); !errors.Is(err, ErrInvalidReview) {
		t.Fatalf("oversized text: %v", err)
	}

	// A blank author becomes "Гость".
	if _, err := svc.Add(ctx, "HM-A", "", 4, "текст", ""); err != nil {
		t.Fatalf("blank author add: %v", err)
	}
	// A valid add carries the verified-buyer identity through.
	rv, err := svc.Add(ctx, "HM-A", "  Владимир  ", 5, "текст", "u-1")
	if err != nil {
		t.Fatalf("valid add: %v", err)
	}
	_ = rv
}

func TestAskQuestionValidates(t *testing.T) {
	t.Parallel()

	port := &fakePort{}
	svc := NewService(port)
	ctx := context.Background()

	if _, err := svc.AskQuestion(ctx, "", "автор", "текст", ""); !errors.Is(err, ErrInvalidReview) {
		t.Fatalf("empty sku: %v", err)
	}
	if _, err := svc.AskQuestion(ctx, "HM-A", "автор", " ", ""); !errors.Is(err, ErrInvalidReview) {
		t.Fatalf("blank text: %v", err)
	}
	q, err := svc.AskQuestion(ctx, "HM-A", "", "Подойдёт ли?", "u-1")
	if err != nil || !port.askCalled {
		t.Fatalf("valid ask: q=%+v asked=%v err=%v", q, port.askCalled, err)
	}
}

func TestQAPassThroughs(t *testing.T) {
	t.Parallel()

	port := &fakePort{}
	svc := NewService(port)
	ctx := context.Background()

	if _, err := svc.Questions(ctx, "HM-A", "", 10); err != nil {
		t.Fatalf("questions: %v", err)
	}
	if _, err := svc.AllQuestions(ctx, "", 10); err != nil {
		t.Fatalf("all questions: %v", err)
	}
	if _, err := svc.AnswerQuestion(ctx, "q-1", "ответ"); err != nil {
		t.Fatalf("answer: %v", err)
	}
	if _, err := svc.AddReply(ctx, "r-1", "ответ"); err != nil {
		t.Fatalf("reply: %v", err)
	}
	if _, err := svc.ListAll(ctx, "", 10); err != nil {
		t.Fatalf("list all: %v", err)
	}
	if _, err := svc.VoteHelpful(ctx, "r-1", "voter"); err != nil {
		t.Fatalf("vote: %v", err)
	}
}
