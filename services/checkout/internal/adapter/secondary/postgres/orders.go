// Package postgres is the checkout secondary adapter: orders with
// idempotency keys (unique constraint wins races) and the transactional
// outbox table (outbox.go).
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

	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/domain/order"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

const idempotencyViolation = "orders_idempotency_key_key"

// orderColumns is the shared SELECT list of both order reads (single and
// list). One column list plus one scanner means a schema change touches a
// single place; the single-order read ignores created_at.
const orderColumns = `id, user_id, status, total_minor, currency, failure_reason, insufficient, payment_tx_id, delivery_method, address, promo_code, discount_minor, created_at`

// itemColumns is the shared SELECT list of both order_items reads; order_id
// leads so the single-order read (which already knows it) shares the shape.
const itemColumns = `order_id, sku, title, quantity, unit_price_minor, currency, discount_percent, campaign_id, COALESCE(merchant_id::text, '') AS merchant_id, COALESCE(shipping_status, '') AS shipping_status, commission_percent, platform_fee_minor`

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
		`INSERT INTO orders (id, idempotency_key, user_id, status, total_minor, currency, delivery_method, address, promo_code, discount_minor)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		oid, idempotencyKey, o.UserID, string(o.Status), o.Total.MinorUnits, o.Total.Currency,
		o.DeliveryMethod, o.Address, o.PromoCode, o.DiscountMinor)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == idempotencyViolation {
			return checkout.ErrDuplicateIdempotencyKey
		}
		return fmt.Errorf("insert order: %w", err)
	}

	for _, it := range o.Items {
		if _, err := tx.Exec(ctx,
			`INSERT INTO order_items (order_id, sku, title, quantity, unit_price_minor, currency, discount_percent, campaign_id, merchant_id, commission_percent, platform_fee_minor)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			oid, it.SKU, it.Title, it.Quantity, it.UnitPrice.MinorUnits, it.UnitPrice.Currency,
			it.DiscountPercent, it.CampaignID, it.MerchantID, it.CommissionPercent, it.PlatformFeeMinor); err != nil {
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

	row, err := scanOrderRow(r.pool.QueryRow(ctx,
		`SELECT `+orderColumns+` FROM orders WHERE id = $1`, oid).Scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return order.Order{}, order.ErrNotFound
	}
	if err != nil {
		return order.Order{}, fmt.Errorf("get order: %w", err)
	}
	o, err := row.order()
	if err != nil {
		return order.Order{}, err
	}

	items, err := r.items(ctx, oid)
	if err != nil {
		return order.Order{}, err
	}
	o.Items = items
	return o, nil
}

// items loads the line items of one order.
func (r *OrderRepository) items(ctx context.Context, oid uuid.UUID) ([]order.Item, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+itemColumns+` FROM order_items WHERE order_id = $1 ORDER BY sku`, oid)
	if err != nil {
		return nil, fmt.Errorf("list order items: %w", err)
	}
	defer rows.Close()

	var items []order.Item
	for rows.Next() {
		row, err := scanItemRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, row.item)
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

	query := `SELECT ` + orderColumns + ` FROM orders`
	var conds []string
	var args []any
	if userID != "" {
		args = append(args, userID)
		conds = append(conds, fmt.Sprintf("user_id = $%d", len(args)))
	}
	if cursor != "" {
		args = append(args, cursorTime, cursorID)
		conds = append(conds, fmt.Sprintf("(created_at, id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, limit+1)
	query += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()

	orders := make([]order.Order, 0, limit)
	var lastCreated, prevCreated time.Time
	var lastID, prevID uuid.UUID
	for rows.Next() {
		row, err := scanOrderRow(rows.Scan)
		if err != nil {
			return nil, "", fmt.Errorf("scan order: %w", err)
		}
		o, err := row.order()
		if err != nil {
			return nil, "", err
		}
		orders = append(orders, o)
		prevCreated, prevID = lastCreated, lastID
		lastCreated, lastID = row.created, row.id
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("list orders: %w", err)
	}

	var next string
	if len(orders) > limit {
		orders = orders[:limit]
		// The cursor anchors on the last RETURNED row (prev read), not on
		// the extra limit+1 row — otherwise the next page skips that row.
		next = encodeOrderCursor(prevCreated, prevID)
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
		`SELECT `+itemColumns+` FROM order_items WHERE order_id = ANY($1) ORDER BY order_id, sku`, ids)
	if err != nil {
		return fmt.Errorf("list order items for page: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		row, err := scanItemRow(rows)
		if err != nil {
			return err
		}
		if o, ok := byID[row.orderID]; ok {
			o.Items = append(o.Items, row.item)
		}
	}
	return rows.Err()
}

// orderRow is the scan target shared by both order reads; both select
// orderColumns, so the list read additionally uses created for its cursor.
type orderRow struct {
	id             uuid.UUID
	userID         string
	status         string
	totalMinor     int64
	currency       string
	reason         *string
	insuffJSON     []byte
	txID           *string
	deliveryMethod string
	address        string
	promoCode      string
	discountMinor  int64
	created        time.Time
}

// scanOrderRow fills orderRow from either a pgx.Row.Scan (single read) or a
// pgx.Rows.Scan (list read); callers wrap the returned error with context.
func scanOrderRow(scan func(dst ...any) error) (orderRow, error) {
	var row orderRow
	err := scan(&row.id, &row.userID, &row.status, &row.totalMinor, &row.currency,
		&row.reason, &row.insuffJSON, &row.txID, &row.deliveryMethod, &row.address,
		&row.promoCode, &row.discountMinor, &row.created)
	return row, err
}

// order decodes the scanned row into the domain aggregate.
func (row orderRow) order() (order.Order, error) {
	o := order.Order{
		ID:     row.id.String(),
		UserID: row.userID,
		Status: order.Status(row.status),
		Total:  order.Money{MinorUnits: row.totalMinor, Currency: row.currency},
	}
	if row.reason != nil {
		o.FailureReason = *row.reason
	}
	if row.txID != nil {
		o.PaymentTxID = *row.txID
	}
	o.DeliveryMethod = row.deliveryMethod
	o.Address = row.address
	o.PromoCode = row.promoCode
	o.DiscountMinor = row.discountMinor
	if len(row.insuffJSON) > 0 {
		if err := json.Unmarshal(row.insuffJSON, &o.Insufficient); err != nil {
			return order.Order{}, fmt.Errorf("decode insufficient: %w", err)
		}
	}
	return o, nil
}

// itemRow is the scan target of both order_items reads: both select
// itemColumns, so the single-order read just ignores the scanned order_id.
type itemRow struct {
	orderID uuid.UUID
	item    order.Item
}

func scanItemRow(rows pgx.Rows) (itemRow, error) {
	var row itemRow
	var cur string
	if err := rows.Scan(&row.orderID, &row.item.SKU, &row.item.Title, &row.item.Quantity,
		&row.item.UnitPrice.MinorUnits, &cur, &row.item.DiscountPercent, &row.item.CampaignID,
		&row.item.MerchantID, &row.item.ShippingStatus, &row.item.CommissionPercent, &row.item.PlatformFeeMinor); err != nil {
		return itemRow{}, fmt.Errorf("scan order item: %w", err)
	}
	row.item.UnitPrice.Currency = cur
	return row, nil
}

// SellerFinance pages the settled commission report lines for one
// merchant (S6) and totals every paid line regardless of the page. The
// keyset cursor walks (created_at, sku) newest-first.
func (r *OrderRepository) SellerFinance(ctx context.Context, merchantID, cursor string, limit int) ([]checkout.FinanceLine, checkout.FinanceTotals, string, error) {
	var cursorTime time.Time
	var cursorSKU string
	if cursor != "" {
		var err error
		cursorTime, cursorSKU, err = decodeFinanceCursor(cursor)
		if err != nil {
			return nil, checkout.FinanceTotals{}, "", fmt.Errorf("%w: bad page token", checkout.ErrInvalidQuery)
		}
	}

	const revenueExpr = `(oi.unit_price_minor * oi.quantity * (100 - oi.discount_percent) / 100)`

	query := `SELECT o.id::text, o.created_at, oi.sku, oi.title, oi.quantity,
		       ` + revenueExpr + ` AS revenue, oi.commission_percent, oi.platform_fee_minor, o.status
		  FROM order_items oi JOIN orders o ON o.id = oi.order_id
		 WHERE oi.merchant_id = $1 AND o.status = 'paid'`
	args := []any{merchantID}
	if cursor != "" {
		args = append(args, cursorTime, cursorSKU)
		query += fmt.Sprintf(" AND (o.created_at, oi.sku) < ($%d, $%d)", len(args)-1, len(args))
	}
	args = append(args, limit+1)
	query += fmt.Sprintf(" ORDER BY o.created_at DESC, oi.sku DESC LIMIT $%d", len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, checkout.FinanceTotals{}, "", fmt.Errorf("seller finance lines: %w", err)
	}
	defer rows.Close()

	lines := make([]checkout.FinanceLine, 0, limit)
	var lastCreated time.Time
	var lastSKU string
	for rows.Next() {
		var l checkout.FinanceLine
		var created time.Time
		if err := rows.Scan(&l.OrderID, &created, &l.SKU, &l.Title, &l.Quantity,
			&l.RevenueMinor, &l.CommissionPercent, &l.FeeMinor, &l.OrderStatus); err != nil {
			return nil, checkout.FinanceTotals{}, "", fmt.Errorf("scan finance line: %w", err)
		}
		l.CreatedAt = created.UTC().Format(time.RFC3339)
		l.PayoutMinor = l.RevenueMinor - l.FeeMinor
		lines = append(lines, l)
		lastCreated, lastSKU = created, l.SKU
	}
	if err := rows.Err(); err != nil {
		return nil, checkout.FinanceTotals{}, "", fmt.Errorf("seller finance lines: %w", err)
	}

	var next string
	if len(lines) > limit {
		lines = lines[:limit]
		next = encodeFinanceCursor(lastCreated, lastSKU)
	}

	totals := checkout.FinanceTotals{}
	totalsRow := r.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(`+revenueExpr+`), 0), COALESCE(SUM(oi.platform_fee_minor), 0),
		        COUNT(*), COALESCE(MAX(oi.currency), 'RUB')
		   FROM order_items oi JOIN orders o ON o.id = oi.order_id
		  WHERE oi.merchant_id = $1 AND o.status = 'paid'`, merchantID)
	if err := totalsRow.Scan(&totals.RevenueMinor, &totals.FeesMinor, &totals.PaidLines, &totals.Currency); err != nil {
		return nil, checkout.FinanceTotals{}, "", fmt.Errorf("seller finance totals: %w", err)
	}
	totals.PayoutMinor = totals.RevenueMinor - totals.FeesMinor
	return lines, totals, next, nil
}

func encodeFinanceCursor(createdAt time.Time, sku string) string {
	return base64.StdEncoding.EncodeToString([]byte(strconv.FormatInt(createdAt.UnixNano(), 10) + "|" + sku))
}

func decodeFinanceCursor(token string) (time.Time, string, error) {
	raw, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return time.Time{}, "", errors.New("malformed finance cursor")
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, "", errors.New("malformed finance cursor")
	}
	nanos, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}, "", errors.New("malformed finance cursor timestamp")
	}
	return time.Unix(0, nanos).UTC(), parts[1], nil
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

var _ checkout.OrderRepository = (*OrderRepository)(nil)

// FrequentlyTogether implements checkout.OrderRepository: SKUs most often
// ordered together with the anchor SKU, by distinct shared orders.
func (r *OrderRepository) FrequentlyTogether(ctx context.Context, sku string, limit int) ([]checkout.SkuCount, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT oi2.sku, count(DISTINCT oi1.order_id)
		   FROM order_items oi1
		   JOIN order_items oi2 ON oi2.order_id = oi1.order_id AND oi2.sku <> oi1.sku
		  WHERE oi1.sku = $1
		  GROUP BY oi2.sku
		  ORDER BY count(DISTINCT oi1.order_id) DESC, oi2.sku
		  LIMIT $2`, sku, limit)
	if err != nil {
		return nil, fmt.Errorf("frequently together: %w", err)
	}
	defer rows.Close()

	items := make([]checkout.SkuCount, 0, limit)
	for rows.Next() {
		var sc checkout.SkuCount
		if err := rows.Scan(&sc.SKU, &sc.Orders); err != nil {
			return nil, fmt.Errorf("frequently together: scan: %w", err)
		}
		items = append(items, sc)
	}
	return items, rows.Err()
}

// PromoDiscount implements checkout.OrderRepository: percent off for an
// active promo code; found=false for unknown or inactive codes.
func (r *OrderRepository) PromoDiscount(ctx context.Context, code string) (int32, bool, error) {
	var percent int32
	var active bool
	err := r.pool.QueryRow(ctx,
		`SELECT discount_percent, active FROM promo_codes WHERE code = $1`, code).
		Scan(&percent, &active)
	if err != nil {
		return 0, false, fmt.Errorf("promo discount: %w", err)
	}
	return percent, active, nil
}

// PickupPoints implements checkout.OrderRepository: the delivery network.
// The city filter is an exact match; "" returns every city (active flag is
// filtered by the use case).
func (r *OrderRepository) PickupPoints(ctx context.Context, city string) ([]checkout.PickupPoint, error) {
	q := `SELECT id, title, city, address, active FROM pickup_points`
	var args []any
	if city != "" {
		q += ` WHERE city = $1`
		args = append(args, city)
	}
	q += ` ORDER BY city, title`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("pickup points: %w", err)
	}
	defer rows.Close()

	items := make([]checkout.PickupPoint, 0, 8)
	for rows.Next() {
		var pt checkout.PickupPoint
		if err := rows.Scan(&pt.ID, &pt.Title, &pt.City, &pt.Address, &pt.Active); err != nil {
			return nil, fmt.Errorf("pickup points: scan: %w", err)
		}
		items = append(items, pt)
	}
	return items, rows.Err()
}

// SellerStats implements checkout.OrderRepository: the 30-day paid rollup
// for one merchant (order count, revenue, top SKUs).
func (r *OrderRepository) SellerStats(ctx context.Context, merchantID string) (checkout.SellerStats, error) {
	var st checkout.SellerStats
	err := r.pool.QueryRow(ctx,
		`SELECT count(DISTINCT o.id), COALESCE(SUM(oi.unit_price_minor * oi.quantity), 0), COALESCE(MAX(oi.currency), 'RUB')
		   FROM order_items oi JOIN orders o ON o.id = oi.order_id
		  WHERE oi.merchant_id = $1 AND o.status = 'paid'`, merchantID).
		Scan(&st.PaidOrders, &st.RevenueMinor, &st.Currency)
	if err != nil {
		return checkout.SellerStats{}, fmt.Errorf("seller stats: %w", err)
	}
	rows, err := r.pool.Query(ctx,
		`SELECT oi.sku, oi.title, SUM(oi.quantity) AS qty, SUM(oi.unit_price_minor * oi.quantity) AS rev
		   FROM order_items oi JOIN orders o ON o.id = oi.order_id
		  WHERE oi.merchant_id = $1 AND o.status = 'paid'
		  GROUP BY oi.sku, oi.title
		  ORDER BY rev DESC
		  LIMIT 5`, merchantID)
	if err != nil {
		return checkout.SellerStats{}, fmt.Errorf("seller stats top: %w", err)
	}
	defer rows.Close()
	st.Top = make([]checkout.SkuRevenue, 0, 5)
	for rows.Next() {
		var t checkout.SkuRevenue
		if err := rows.Scan(&t.SKU, &t.Title, &t.Qty, &t.RevenueMinor); err != nil {
			return checkout.SellerStats{}, fmt.Errorf("seller stats top scan: %w", err)
		}
		st.Top = append(st.Top, t)
	}
	return st, rows.Err()
}

// ListSellerOrders implements checkout.OrderRepository: orders carrying
// lines of one merchant, newest first, with the merchant-line totals.
func (r *OrderRepository) ListSellerOrders(ctx context.Context, merchantID, cursor string, limit int) ([]checkout.SellerOrder, string, error) {
	var cursorTime time.Time
	var cursorID uuid.UUID
	if cursor != "" {
		var err error
		cursorTime, cursorID, err = decodeOrderCursor(cursor)
		if err != nil {
			return nil, "", fmt.Errorf("%w: bad page token", checkout.ErrInvalidQuery)
		}
	}

	query := `SELECT o.id, o.status, COALESCE(SUM(oi.unit_price_minor * oi.quantity), 0) AS rev, MAX(oi.currency), MAX(o.created_at)
		    FROM order_items oi JOIN orders o ON o.id = oi.order_id
		   WHERE oi.merchant_id = $1`
	args := []any{merchantID}
	if cursor != "" {
		args = append(args, cursorTime, cursorID)
		query += fmt.Sprintf(" AND (o.created_at, o.id) < ($%d, $%d)", len(args)-1, len(args))
	}
	query += " GROUP BY o.id, o.status, o.created_at"
	args = append(args, limit+1)
	query += fmt.Sprintf(" ORDER BY MAX(o.created_at) DESC, o.id DESC LIMIT $%d", len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list seller orders: %w", err)
	}

	type meta struct {
		id      uuid.UUID
		status  string
		rev     int64
		cur     string
		created time.Time
	}
	var metas []meta
	var lastCreated time.Time
	var lastID uuid.UUID
	for rows.Next() {
		var m meta
		if err := rows.Scan(&m.id, &m.status, &m.rev, &m.cur, &m.created); err != nil {
			return nil, "", fmt.Errorf("scan seller order: %w", err)
		}
		metas = append(metas, m)
		lastCreated, lastID = m.created, m.id
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("list seller orders: %w", err)
	}
	rows.Close()

	var next string
	if len(metas) > limit {
		metas = metas[:limit]
		next = encodeOrderCursor(lastCreated, lastID)
	}

	out := make([]checkout.SellerOrder, 0, len(metas))
	for _, m := range metas {
		lines, err := r.sellerLines(ctx, merchantID, m.id)
		if err != nil {
			return nil, "", err
		}
		out = append(out, checkout.SellerOrder{
			ID:           m.id.String(),
			Status:       m.status,
			RevenueMinor: m.rev,
			Currency:     m.cur,
			CreatedAt:    m.created.UTC().Format(time.RFC3339),
			Lines:        lines,
		})
	}
	return out, next, nil
}

// sellerLines loads one order's merchant lines.
func (r *OrderRepository) sellerLines(ctx context.Context, merchantID string, orderID uuid.UUID) ([]checkout.SellerOrderLine, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT sku, title, quantity, unit_price_minor * quantity
		   FROM order_items
		  WHERE order_id = $1 AND merchant_id = $2
		  ORDER BY sku`, orderID, merchantID)
	if err != nil {
		return nil, fmt.Errorf("seller lines: %w", err)
	}
	defer rows.Close()
	lines := make([]checkout.SellerOrderLine, 0, 4)
	for rows.Next() {
		var l checkout.SellerOrderLine
		if err := rows.Scan(&l.SKU, &l.Title, &l.Quantity, &l.RevenueMinor); err != nil {
			return nil, fmt.Errorf("seller lines scan: %w", err)
		}
		lines = append(lines, l)
	}
	return lines, rows.Err()
}

// SetLineShipping implements checkout.OrderRepository: persist the new
// shipping status of one merchant line.
func (r *OrderRepository) SetLineShipping(ctx context.Context, orderID, sku, merchantID, status string) (checkout.ShippingLine, error) {
	var l checkout.ShippingLine
	err := r.pool.QueryRow(ctx,
		`UPDATE order_items SET shipping_status = $4
		  WHERE order_id = $1 AND sku = $2 AND merchant_id = $3
		  RETURNING sku, shipping_status`, orderID, sku, merchantID, status).
		Scan(&l.SKU, &l.Status)
	if err != nil {
		return checkout.ShippingLine{}, fmt.Errorf("set line shipping: %w", err)
	}
	return l, nil
}

// GetLineShipping implements checkout.OrderRepository: the current shipping
// status of one merchant line ("" = not started).
func (r *OrderRepository) GetLineShipping(ctx context.Context, orderID, sku, merchantID string) (checkout.ShippingLine, error) {
	var l checkout.ShippingLine
	var status string
	err := r.pool.QueryRow(ctx,
		`SELECT sku, COALESCE(shipping_status, '') FROM order_items
		  WHERE order_id = $1 AND sku = $2 AND merchant_id = $3`, orderID, sku, merchantID).
		Scan(&l.SKU, &status)
	if err != nil {
		return checkout.ShippingLine{}, fmt.Errorf("get line shipping: %w", err)
	}
	l.Status = status
	return l, nil
}

// SaveLineShipping implements checkout.OrderRepository: persist the new
// shipping status of one merchant line.
func (r *OrderRepository) SaveLineShipping(ctx context.Context, orderID, sku, merchantID, status string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE order_items SET shipping_status = $4
		  WHERE order_id = $1 AND sku = $2 AND merchant_id = $3`, orderID, sku, merchantID, status)
	if err != nil {
		return fmt.Errorf("save line shipping: %w", err)
	}
	return nil
}
