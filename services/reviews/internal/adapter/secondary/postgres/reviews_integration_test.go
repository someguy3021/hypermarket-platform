
// Integration tests for the reviews persistence: reviews, running rating
// aggregate, helpful votes, seller replies and buyer Q&A. They need a real
// Postgres: set TEST_PG_DSN to enable (skipped otherwise). The suite
// applies the service's own migrations first and wipes the tables, so any
// empty database works (the deploy runner uses a scratch database).
//
//	TEST_PG_DSN=postgres://hm:hm-dev-password@localhost:5432/reviews?sslmode=disable \
//	    go test ./internal/adapter/secondary/postgres/ -run TestIntegration
package postgres

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/reviews/internal/domain/review"
	"github.com/someguy3021/hypermarket-platform/services/reviews/internal/usecase/reviews"
)

func integrationDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN is not set; integration test skipped")
	}
	return dsn
}

func newReviewsPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := integrationDSN(t)
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := Migrate(context.Background(), dsn, "up", slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM questions`,
		`DELETE FROM review_votes`,
		`DELETE FROM reviews`,
		`DELETE FROM product_ratings`,
	} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("reset: %v: %v", q, err)
		}
	}
	return pool
}

func TestIntegrationReviewRoundtripAndAggregate(t *testing.T) {
	pool := newReviewsPool(t)
	repo := NewReviewRepository(pool)
	ctx := context.Background()

	// Three reviews on one SKU: the running aggregate updates atomically.
	for i, rating := range []int32{5, 4, 3} {
		added, err := repo.Add(ctx, review.Review{
			SKU: "HM-INT-001", Author: fmt.Sprintf("Автор %d", i),
			Rating: rating, Text: "Текст отзыва",
		})
		if err != nil {
			t.Fatalf("add %d: %v", rating, err)
		}
		if added.ID == "" || added.CreatedAt == "" {
			t.Fatalf("added review drifted: %+v", added)
		}
	}

	list, next, err := repo.List(ctx, reviews.ListQuery{SKU: "HM-INT-001", Limit: 10})
	if err != nil || len(list) != 3 || next != "" {
		t.Fatalf("list: %d items next=%q err=%v", len(list), next, err)
	}

	rating, known, err := repo.Rating(ctx, "HM-INT-001")
	if err != nil || !known {
		t.Fatalf("rating known=%v err=%v", known, err)
	}
	if rating.Count != 3 {
		t.Fatalf("aggregate drifted: %+v", rating)
	}
	// The Ratings batch answers for the same SKU too.
	batch, err := repo.Ratings(ctx, []string{"HM-INT-001", "HM-UNKNOWN"})
	if err != nil || len(batch) != 1 {
		t.Fatalf("ratings batch: %v err=%v", batch, err)
	}

	// An unknown SKU has no aggregate: known=false.
	if _, known, err := repo.Rating(ctx, "HM-UNKNOWN"); err != nil || known {
		t.Fatalf("unknown rating: known=%v err=%v", known, err)
	}
}

func TestIntegrationListAllAndVotesAndReply(t *testing.T) {
	pool := newReviewsPool(t)
	repo := NewReviewRepository(pool)
	ctx := context.Background()

	first, err := repo.Add(ctx, review.Review{SKU: "HM-INT-002", Author: "А", Rating: 5, Text: "т"})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := repo.Add(ctx, review.Review{SKU: "HM-INT-002", Author: "Б", Rating: 4, Text: "т"}); err != nil {
		t.Fatalf("seed2: %v", err)
	}

	all, _, err := repo.ListAll(ctx, "", 10)
	if err != nil || len(all) < 2 {
		t.Fatalf("list all: %d err=%v", len(all), err)
	}

	// One helpful vote per voter: the second identical vote is a no-op
	// with the same count.
	n1, err := repo.VoteHelpful(ctx, first.ID, "voter-1")
	if err != nil || n1 != 1 {
		t.Fatalf("vote 1: %d err=%v", n1, err)
	}
	n2, err := repo.VoteHelpful(ctx, first.ID, "voter-1")
	if err != nil || n2 != 1 {
		t.Fatalf("repeat vote must be a no-op: %d err=%v", n2, err)
	}

	// The seller reply attaches and reads back with timestamps.
	replied, err := repo.AddReply(ctx, first.ID, "Спасибо за отзыв!")
	if err != nil || replied.ReplyText != "Спасибо за отзыв!" || replied.RepliedAt == "" {
		t.Fatalf("reply: %+v err=%v", replied, err)
	}
}

func TestIntegrationQuestionAskListAnswer(t *testing.T) {
	pool := newReviewsPool(t)
	repo := NewReviewRepository(pool)
	ctx := context.Background()

	// The buyer asks on two SKUs.
	q1, err := repo.AskQuestion(ctx, review.Question{SKU: "HM-INT-003", Author: "Никита", Text: "Подойдёт ли?", UserID: "u-1"})
	if err != nil || q1.ID == "" {
		t.Fatalf("ask: %+v err=%v", q1, err)
	}
	if _, err := repo.AskQuestion(ctx, review.Question{SKU: "HM-INT-004", Author: "Олег", Text: "Когда доставка?"}); err != nil {
		t.Fatalf("ask2: %v", err)
	}

	// Per-SKU list sees only its own questions.
	page, next, err := repo.Questions(ctx, "HM-INT-003", "", 10)
	if err != nil || len(page) != 1 || next != "" {
		t.Fatalf("questions: %d next=%q err=%v", len(page), next, err)
	}
	if page[0].AnswerText != "" {
		t.Fatalf("fresh question must be unanswered: %+v", page[0])
	}

	// The store-wide listing sees both.
	all, _, err := repo.AllQuestions(ctx, "", 10)
	if err != nil || len(all) != 2 {
		t.Fatalf("all questions: %d err=%v", len(all), err)
	}

	// The merchant answers once; the answer is public history.
	ans, err := repo.AnswerQuestion(ctx, q1.ID, "Да, хватит для стрима")
	if err != nil || ans.AnswerText != "Да, хватит для стрима" || ans.AnsweredAt == "" {
		t.Fatalf("answer: %+v err=%v", ans, err)
	}

	// Re-answering the same question is rejected.
	if _, err := repo.AnswerQuestion(ctx, q1.ID, "другой ответ"); err == nil {
		t.Fatal("re-answering must be rejected")
	}

	// An unknown question id maps to the invalid-query error.
	if _, err := repo.AnswerQuestion(ctx, "11111111-1111-1111-1111-111111111111", "x"); !errors.Is(err, reviews.ErrInvalidQuery) {
		t.Fatalf("unknown question: %v", err)
	}
}
