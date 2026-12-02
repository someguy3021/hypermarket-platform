// Package postgres is the checkout secondary adapter: orders with
// idempotency keys (unique constraint wins races) and the transactional
// outbox table.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	relay "github.com/someguy3021/hypermarket-platform/services/checkout/internal/adapter/secondary/outboxrelay"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/domain/order"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

const idempotencyViolation = "orders_idempotency_key_key"

// OrderRepository implements checkout.OrderRepository.
type OrderRepository struct {
	pool *pgxpool.Pool
}

func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

func (r *OrderRepository) Create(ctx context.Context, o order.Order, idempotencyKey string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin create order: %w", err)
	}
	defer tx.Rollback(ctx)

	oid, parseErr := uuid.Parse(o.ID)
	if parseErr != nil {
		return fmt.Errorf("%w: order id must be a UUID", order.ErrInvalid)
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO orders (id, idempotency_key, user_id, status, total_minor, currency)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		oid, idempotencyKey, o.UserID, string(o.Status), o.Total.MinorUnits, o.Total.Currency)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == idempotencyViolation {
			return checkout.ErrDuplicateIdempotencyKey
		}
		return fmt.Errorf("insert order: %w", err)
	}

	for _, it := range o.Items {
		if _, err := tx.Exec(ctx,
			`INSERT INTO order_items (order_id, sku, title, quantity, unit_price_minor, currency)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			oid, it.SKU, it.Title, it.Quantity, it.UnitPrice.MinorUnits, it.UnitPrice.Currency); err != nil {
			return fmt.Errorf("insert order item: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit create order: %w", err)
	}
	return nil
}

func (r *OrderRepository) FindByIdempotencyKey(ctx context.Context, key string) (order.Order, bool, error) {
	var oid uuid.UUID
	err := r.pool.QueryRow(ctx,
		`SELECT id FROM orders WHERE idempotency_key = $1`, key).Scan(&oid)
	if errors.Is(err, pgx.ErrNoRows) {
		return order.Order{}, false, nil
	}
	if err != nil {
		return order.Order{}, false, fmt.Errorf("find by idempotency key: %w", err)
	}
	o, err := r.Get(ctx, oid.String())
	if err != nil {
		return order.Order{}, false, err
	}
	return o, true, nil
}

func (r *OrderRepository) Get(ctx context.Context, id string) (order.Order, error) {
	oid, err := uuid.Parse(id)
	if err != nil {
		return order.Order{}, order.ErrNotFound
	}

	var (
		o          order.Order
		totalMinor int64
		currency   string
		reason     *string
		insuffJSON []byte
		txID       *string
	)
	err = r.pool.QueryRow(ctx,
		`SELECT id, user_id, status, total_minor, currency, failure_reason, insufficient, payment_tx_id
		 FROM orders WHERE id = $1`, oid).
		Scan(&o.ID, &o.UserID, &o.Status, &totalMinor, &currency, &reason, &insuffJSON, &txID)
	if errors.Is(err, pgx.ErrNoRows) {
		return order.Order{}, order.ErrNotFound
	}
	if err != nil {
		return order.Order{}, fmt.Errorf("get order: %w", err)
	}
	o.Total = order.Money{MinorUnits: totalMinor, Currency: currency}
	if reason != nil {
		o.FailureReason = *reason
	}
	if txID != nil {
		o.PaymentTxID = *txID
	}
	if len(insuffJSON) > 0 {
		if err := json.Unmarshal(insuffJSON, &o.Insufficient); err != nil {
			return order.Order{}, fmt.Errorf("decode insufficient: %w", err)
		}
	}

	items, err := r.items(ctx, oid)
	if err != nil {
		return order.Order{}, err
	}
	o.Items = items
	return o, nil
}

func (r *OrderRepository) items(ctx context.Context, oid uuid.UUID) ([]order.Item, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT sku, title, quantity, unit_price_minor, currency
		 FROM order_items WHERE order_id = $1 ORDER BY sku`, oid)
	if err != nil {
		return nil, fmt.Errorf("list order items: %w", err)
	}
	defer rows.Close()

	var items []order.Item
	for rows.Next() {
		var it order.Item
		var cur string
		if err := rows.Scan(&it.SKU, &it.Title, &it.Quantity, &it.UnitPrice.MinorUnits, &cur); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		it.UnitPrice.Currency = cur
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *OrderRepository) SaveStatus(ctx context.Context, o order.Order) error {
	oid, err := uuid.Parse(o.ID)
	if err != nil {
		return fmt.Errorf("%w: order id must be a UUID", order.ErrInvalid)
	}
	var reason *string
	if o.FailureReason != "" {
		reason = &o.FailureReason
	}
	var txID *string
	if o.PaymentTxID != "" {
		txID = &o.PaymentTxID
	}
	var insuffJSON []byte
	if len(o.Insufficient) > 0 {
		if insuffJSON, err = json.Marshal(o.Insufficient); err != nil {
			return fmt.Errorf("encode insufficient: %w", err)
		}
	}
	tag, err := r.pool.Exec(ctx,
		`UPDATE orders SET status = $2, failure_reason = $3, insufficient = $4,
		        payment_tx_id = $5, updated_at = now()
		 WHERE id = $1`, oid, string(o.Status), reason, insuffJSON, txID)
	if err != nil {
		return fmt.Errorf("save order status: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("save order status: order %s vanished", o.ID)
	}
	return nil
}

// OutboxRepository implements checkout.OutboxRepository.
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

var (
	_ checkout.OrderRepository = (*OrderRepository)(nil)
	_ checkout.OutboxRepository = (*OutboxRepository)(nil)
)
