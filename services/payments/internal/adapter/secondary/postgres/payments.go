// Package postgres is the payments secondary adapter: one row per order,
// partial unique index guards the charged state (the double-charge guard's
// DB half), webhook deliveries dedupe by id.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/money"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/payment"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/usecase/charge"
)

// PaymentRepository implements charge.Repository.
type PaymentRepository struct {
	pool *pgxpool.Pool
}

func NewPaymentRepository(pool *pgxpool.Pool) *PaymentRepository {
	return &PaymentRepository{pool: pool}
}

const paymentColumns = `order_id, status, amount_minor, currency, tx_id, attempts`

func (r *PaymentRepository) UpsertPending(ctx context.Context, p payment.Payment) (payment.Payment, error) {
	row := r.pool.QueryRow(ctx,
		`INSERT INTO payments (order_id, status, amount_minor, currency)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (order_id) DO UPDATE SET updated_at = now()
		 RETURNING `+paymentColumns,
		p.OrderID, string(p.Status), p.Amount.MinorUnits, p.Amount.Currency)
	return scanPayment(row)
}

func (r *PaymentRepository) Save(ctx context.Context, p payment.Payment) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE payments SET status = $2, tx_id = $3, attempts = $4, updated_at = now()
		 WHERE order_id = $1`,
		p.OrderID, string(p.Status), p.TxID, p.Attempts)
	if err != nil {
		return fmt.Errorf("save payment: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("save payment: order %s vanished", p.OrderID)
	}
	return nil
}

func (r *PaymentRepository) Get(ctx context.Context, orderID string) (payment.Payment, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT `+paymentColumns+` FROM payments WHERE order_id = $1`, orderID)
	p, err := scanPayment(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return payment.Payment{}, payment.ErrNotFound
	}
	if err != nil {
		return payment.Payment{}, err
	}
	return p, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPayment(r rowScanner) (payment.Payment, error) {
	var (
		p           payment.Payment
		status      string
		amountMinor int64
		currency    string
		txID        *string
	)
	if err := r.Scan(&p.OrderID, &status, &amountMinor, &currency, &txID, &p.Attempts); err != nil {
		return payment.Payment{}, err
	}
	p.Status = payment.Status(status)
	p.Amount = money.Money{MinorUnits: amountMinor, Currency: currency}
	if txID != nil {
		p.TxID = *txID
	}
	return p, nil
}

// WebhookRepository implements charge.WebhookStore.
type WebhookRepository struct {
	pool *pgxpool.Pool
}

func NewWebhookRepository(pool *pgxpool.Pool) *WebhookRepository {
	return &WebhookRepository{pool: pool}
}

func (r *WebhookRepository) InsertDelivery(ctx context.Context, deliveryID, orderID, status, txID string) (bool, error) {
	tag, err := r.pool.Exec(ctx,
		`INSERT INTO webhook_deliveries (delivery_id, order_id, status, tx_id)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (delivery_id) DO NOTHING`,
		deliveryID, orderID, status, txID)
	if err != nil {
		return false, fmt.Errorf("insert webhook delivery: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

var (
	_ charge.Repository    = (*PaymentRepository)(nil)
	_ charge.WebhookStore  = (*WebhookRepository)(nil)
)
