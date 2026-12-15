package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	relay "github.com/someguy3021/hypermarket-platform/services/checkout/internal/adapter/secondary/outboxrelay"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

// OutboxRepository implements checkout.OutboxRepository: rows the relay
// polls, publishes to Kafka and marks with a watermark.
type OutboxRepository struct {
	pool *pgxpool.Pool
}

func NewOutboxRepository(pool *pgxpool.Pool) *OutboxRepository {
	return &OutboxRepository{pool: pool}
}

func (r *OutboxRepository) Insert(ctx context.Context, event checkout.OutboxEvent) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO outbox (aggregate_id, event_type, payload) VALUES ($1, $2, $3)`,
		event.AggregateID, event.EventType, event.Payload)
	if err != nil {
		return fmt.Errorf("insert outbox: %w", err)
	}
	return nil
}

// FetchUnpublished returns up to limit unpublished events in row-id order.
func (r *OutboxRepository) FetchUnpublished(ctx context.Context, limit int) ([]relay.OutboxRow, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, aggregate_id, event_type, payload
		 FROM outbox WHERE published_at IS NULL ORDER BY id LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("fetch unpublished outbox: %w", err)
	}
	defer rows.Close()

	var out []relay.OutboxRow
	for rows.Next() {
		var row relay.OutboxRow
		if err := rows.Scan(&row.RowID, &row.Event.AggregateID, &row.Event.EventType, &row.Event.Payload); err != nil {
			return nil, fmt.Errorf("scan outbox row: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// MarkPublished stamps the relay's watermark. A crash here may replay events
// (at-least-once); consumers dedupe by (order_id, event_type).
func (r *OutboxRepository) MarkPublished(ctx context.Context, rowIDs []int64) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE outbox SET published_at = now() WHERE id = ANY($1) AND published_at IS NULL`, rowIDs)
	if err != nil {
		return fmt.Errorf("mark published outbox: %w", err)
	}
	if tag.RowsAffected() != int64(len(rowIDs)) {
		return fmt.Errorf("mark published: affected %d of %d rows", tag.RowsAffected(), len(rowIDs))
	}
	return nil
}

var _ checkout.OutboxRepository = (*OutboxRepository)(nil)
