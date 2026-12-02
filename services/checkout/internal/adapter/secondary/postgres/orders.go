// Package postgres is the checkout secondary adapter: orders with
// idempotency keys (unique constraint wins races) and the transactional
// outbox table.
package postgres

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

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
			`INSERT INTO order_items (order_id, sku, title, quantity, unit_price_minor, currency, discount_percent, campaign_id)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			oid, it.SKU, it.Title, it.Quantity, it.UnitPrice.MinorUnits, it.UnitPrice.Currency,
			it.DiscountPercent, it.CampaignID); err != nil {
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
		`SELECT sku, title, quantity, unit_price_minor, currency, discount_percent, campaign_id
		 FROM order_items WHERE order_id = $1 ORDER BY sku`, oid)
	if err != nil {
		return nil, fmt.Errorf("list order items: %w", err)
	}
	defer rows.Close()

	var items []order.Item
	for rows.Next() {
		var it order.Item
		var cur string
		if err := rows.Scan(&it.SKU, &it.Title, &it.Quantity, &it.UnitPrice.MinorUnits, &cur,
			&it.DiscountPercent, &it.CampaignID); err != nil {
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

// ListOrders returns one keyset page, newest first; userID "" means all.
func (r *OrderRepository) ListOrders(ctx context.Context, userID, cursor string, limit int) ([]order.Order, string, error) {
	var cursorTime time.Time
	var cursorID uuid.UUID
	if cursor != "" {
		var err error
		cursorTime, cursorID, err = decodeOrderCursor(cursor)
		if err != nil {
			return nil, "", fmt.Errorf("%w: bad page token", checkout.ErrInvalidQuery)
		}
	}

	query := `SELECT o.id, o.user_id, o.status, o.total_minor, o.currency, o.failure_reason, o.insufficient, o.payment_tx_id
		 FROM orders o`
	var conds []string
	var args []any
	if userID != "" {
		args = append(args, userID)
		conds = append(conds, fmt.Sprintf("o.user_id = $%d", len(args)))
	}
	if cursor != "" {
		args = append(args, cursorTime, cursorID)
		conds = append(conds, fmt.Sprintf("(o.created_at, o.id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, limit+1)
	query += fmt.Sprintf(" ORDER BY o.created_at DESC, o.id DESC LIMIT $%d", len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()

	orders := make([]order.Order, 0, limit)
	var lastCreated time.Time
	var lastID uuid.UUID
	for rows.Next() {
		var (
			o          order.Order
			oid        uuid.UUID
			status     string
			totalMinor int64
			currency   string
			reason     *string
			insuffJSON []byte
			txID       *string
			created    time.Time
		)
		if err := rows.Scan(&oid, &o.UserID, &status, &totalMinor, &currency,
			&reason, &insuffJSON, &txID, &created); err != nil {
			return nil, "", fmt.Errorf("scan order: %w", err)
		}
		o.ID, o.Status = oid.String(), order.Status(status)
		o.Total = order.Money{MinorUnits: totalMinor, Currency: currency}
		if reason != nil {
			o.FailureReason = *reason
		}
		if txID != nil {
			o.PaymentTxID = *txID
		}
		if len(insuffJSON) > 0 {
			if err := json.Unmarshal(insuffJSON, &o.Insufficient); err != nil {
				return nil, "", fmt.Errorf("decode insufficient: %w", err)
			}
		}
		orders = append(orders, o)
		lastCreated, lastID = created, oid
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("list orders: %w", err)
	}

	var next string
	if len(orders) > limit {
		orders = orders[:limit]
		next = encodeOrderCursor(lastCreated, lastID)
	}
	if err := r.loadItemsForPage(ctx, orders); err != nil {
		return nil, "", err
	}
	return orders, next, nil
}

// loadItemsForPage attaches items for a whole page in one query.
func (r *OrderRepository) loadItemsForPage(ctx context.Context, orders []order.Order) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(orders))
	byID := make(map[uuid.UUID]*order.Order, len(orders))
	for i := range orders {
		oid, err := uuid.Parse(orders[i].ID)
		if err != nil {
			return fmt.Errorf("parse order id %s: %w", orders[i].ID, err)
		}
		ids = append(ids, oid)
		byID[oid] = &orders[i]
	}

	rows, err := r.pool.Query(ctx,
		`SELECT order_id, sku, title, quantity, unit_price_minor, currency, discount_percent, campaign_id
		 FROM order_items WHERE order_id = ANY($1) ORDER BY order_id, sku`, ids)
	if err != nil {
		return fmt.Errorf("list order items for page: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var oid uuid.UUID
		var it order.Item
		var cur string
		if err := rows.Scan(&oid, &it.SKU, &it.Title, &it.Quantity, &it.UnitPrice.MinorUnits, &cur,
			&it.DiscountPercent, &it.CampaignID); err != nil {
			return fmt.Errorf("scan order item: %w", err)
		}
		it.UnitPrice.Currency = cur
		if o, ok := byID[oid]; ok {
			o.Items = append(o.Items, it)
		}
	}
	return rows.Err()
}

func encodeOrderCursor(createdAt time.Time, id uuid.UUID) string {
	token := strconv.FormatInt(createdAt.UnixNano(), 10) + "|" + id.String()
	return base64.StdEncoding.EncodeToString([]byte(token))
}

func decodeOrderCursor(token string) (time.Time, uuid.UUID, error) {
	raw, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return time.Time{}, uuid.UUID{}, err
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, uuid.UUID{}, errors.New("malformed cursor")
	}
	nanos, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}, uuid.UUID{}, errors.New("malformed cursor timestamp")
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return time.Time{}, uuid.UUID{}, errors.New("malformed cursor id")
	}
	return time.Unix(0, nanos).UTC(), id, nil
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
	_ checkout.OrderRepository  = (*OrderRepository)(nil)
	_ checkout.OutboxRepository = (*OutboxRepository)(nil)
)
