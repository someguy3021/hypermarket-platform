package postgres

// Buyer Q&A (S5): questions land on a SKU, the merchant answers once.
// The keyset cursor mirrors the reviews list (created_at, id).

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/someguy3021/hypermarket-platform/services/reviews/internal/domain/review"
	"github.com/someguy3021/hypermarket-platform/services/reviews/internal/usecase/reviews"
)

const questionCols = `id, sku, author, text, answer_text, answered_at, created_at`

func scanQuestion(r pgx.Row) (review.Question, string, error) {
	var q review.Question
	var id uuid.UUID
	var created time.Time
	var answered *time.Time
	if err := r.Scan(&id, &q.SKU, &q.Author, &q.Text, &q.AnswerText, &answered, &created); err != nil {
		return review.Question{}, "", err
	}
	q.ID, q.CreatedAt = id.String(), created.UTC().Format(time.RFC3339)
	if answered != nil {
		q.AnsweredAt = answered.UTC().Format(time.RFC3339)
	}
	return q, id.String(), nil
}

// AskQuestion implements reviews.Repository: inserts the question.
func (r *ReviewRepository) AskQuestion(ctx context.Context, q review.Question) (review.Question, error) {
	id := uuid.New()
	var created time.Time
	err := r.pool.QueryRow(ctx,
		`INSERT INTO questions (id, sku, author, user_id, text)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING created_at`,
		id, q.SKU, q.Author, q.UserID, q.Text).Scan(&created)
	if err != nil {
		return review.Question{}, fmt.Errorf("ask question: %w", err)
	}
	q.ID, q.CreatedAt = id.String(), created.UTC().Format(time.RFC3339)
	return q, nil
}

// Questions implements reviews.Repository: one page of a SKU's questions,
// newest first, keyset-paginated.
func (r *ReviewRepository) Questions(ctx context.Context, sku, cursor string, limit int) ([]review.Question, string, error) {
	var cursorTime time.Time
	var cursorID uuid.UUID
	if cursor != "" {
		var err error
		cursorTime, cursorID, err = decodeCursor(cursor)
		if err != nil {
			return nil, "", fmt.Errorf("%w: bad page token", reviews.ErrInvalidQuery)
		}
	}

	query := `SELECT ` + questionCols + ` FROM questions WHERE sku = $1`
	args := []any{sku}
	if cursor != "" {
		args = append(args, cursorTime, cursorID)
		query += fmt.Sprintf(" AND (created_at, id) < ($%d, $%d)", len(args)-1, len(args))
	}
	args = append(args, limit+1)
	query += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list questions: %w", err)
	}
	defer rows.Close()
	return collectQuestions(rows, limit)
}

// AllQuestions implements reviews.Repository: the seller cabinet listing
// across every SKU, newest first.
func (r *ReviewRepository) AllQuestions(ctx context.Context, cursor string, limit int) ([]review.Question, string, error) {
	var cursorTime time.Time
	var cursorID uuid.UUID
	if cursor != "" {
		var err error
		cursorTime, cursorID, err = decodeCursor(cursor)
		if err != nil {
			return nil, "", fmt.Errorf("%w: bad page token", reviews.ErrInvalidQuery)
		}
	}

	query := `SELECT ` + questionCols + ` FROM questions`
	args := []any{}
	if cursor != "" {
		args = append(args, cursorTime, cursorID)
		query += fmt.Sprintf(" WHERE (created_at, id) < ($%d, $%d)", len(args)-1, len(args))
	}
	args = append(args, limit+1)
	query += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list all questions: %w", err)
	}
	defer rows.Close()
	return collectQuestions(rows, limit)
}

// AnswerQuestion implements reviews.Repository: the merchant's single
// answer; re-answering is rejected (the answer is public history).
func (r *ReviewRepository) AnswerQuestion(ctx context.Context, questionID, answerText string) (review.Question, error) {
	id, err := uuid.Parse(questionID)
	if err != nil {
		return review.Question{}, fmt.Errorf("%w: bad question id", reviews.ErrInvalidQuery)
	}
	row := r.pool.QueryRow(ctx,
		`UPDATE questions SET answer_text = $1, answered_at = now()
		  WHERE id = $2 AND answer_text = ''
		  RETURNING `+questionCols,
		answerText, id)
	q, _, scanErr := scanQuestion(row)
	if errors.Is(scanErr, pgx.ErrNoRows) {
		return review.Question{}, fmt.Errorf("%w: question not found or already answered", reviews.ErrInvalidQuery)
	}
	if scanErr != nil {
		return review.Question{}, fmt.Errorf("answer question: %w", scanErr)
	}
	return q, nil
}

func collectQuestions(rows pgx.Rows, limit int) ([]review.Question, string, error) {
	items := make([]review.Question, 0, limit)
	var lastTime time.Time
	var lastID uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		var created time.Time
		q := review.Question{}
		var answered *time.Time
		if err := rows.Scan(&id, &q.SKU, &q.Author, &q.Text, &q.AnswerText, &answered, &created); err != nil {
			return nil, "", fmt.Errorf("scan question: %w", err)
		}
		q.ID, q.CreatedAt = id.String(), created.UTC().Format(time.RFC3339)
		if answered != nil {
			q.AnsweredAt = answered.UTC().Format(time.RFC3339)
		}
		items = append(items, q)
		lastTime, lastID = created, id
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("list questions: %w", err)
	}
	var next string
	if len(items) > limit {
		items = items[:limit]
		next = encodeCursor(lastTime, lastID)
	}
	return items, next, nil
}
