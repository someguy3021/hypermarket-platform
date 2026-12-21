// Integration tests for payments persistence: the one-payment-per-order
// upsert, the save path and the webhook delivery dedupe. Set TEST_PG_DSN
// to enable (skipped otherwise); the suite applies the service's own
// migrations, so any empty database works.
package postgres

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/money"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/payment"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN is not set; integration test skipped")
	}
	return dsn
}

// newRepos migrates the scratch database and wipes payments tables.
func newRepos(t *testing.T) (*PaymentRepository, *WebhookRepository) {
	t.Helper()
	dsn := testDSN(t)
	if err := Migrate(context.Background(), dsn, "up", slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	for _, q := range []string{`DELETE FROM webhook_deliveries`, `DELETE FROM payments`} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("reset: %v: %v", q, err)
		}
	}
	return NewPaymentRepository(pool), NewWebhookRepository(pool)
}

// TestIntegrationPaymentLifecycle: pending upsert (idempotent per order) ->
// charged save -> get roundtrip; a missing order is ErrNotFound.
func TestIntegrationPaymentLifecycle(t *testing.T) {
	payments, _ := newRepos(t)
	ctx := context.Background()

	p := payment.Payment{
		OrderID: uuid.NewString(), Status: payment.StatusPending,
		Amount: money.Money{MinorUnits: 93970, Currency: "RUB"},
	}

	pending, err := payments.UpsertPending(ctx, p)
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if pending.Status != payment.StatusPending || pending.Amount.MinorUnits != 93970 {
		t.Fatalf("pending: %+v", pending)
	}

	// The double-charge guard: a second upsert for the same order must not
	// create a second row.
	if _, err := payments.UpsertPending(ctx, p); err != nil {
		t.Fatalf("second upsert: %v", err)
	}

	p.TxID = "tx-42"
	p.Attempts = 1
	p.Status = payment.StatusCharged
	if err := payments.Save(ctx, p); err != nil {
		t.Fatalf("save: %v", err)
	}

	got, err := payments.Get(ctx, p.OrderID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != payment.StatusCharged || got.TxID != "tx-42" || got.Attempts != 1 {
		t.Fatalf("charged payment: %+v", got)
	}

	if _, err := payments.Get(ctx, uuid.NewString()); err != payment.ErrNotFound {
		t.Fatalf("missing payment: %v, want ErrNotFound", err)
	}

	vanished := p
	vanished.OrderID = uuid.NewString()
	if err := payments.Save(ctx, vanished); err == nil {
		t.Fatal("save for a vanished order must fail")
	}
}

// TestIntegrationWebhookDeliveryDedupe: the same delivery id replays once.
func TestIntegrationWebhookDeliveryDedupe(t *testing.T) {
	_, webhooks := newRepos(t)
	ctx := context.Background()

	oid := uuid.NewString()
	first, err := webhooks.InsertDelivery(ctx, "dlv-1", oid, "charged", "tx-42")
	if err != nil || !first {
		t.Fatalf("first delivery: (%v, %v)", first, err)
	}
	second, err := webhooks.InsertDelivery(ctx, "dlv-1", oid, "charged", "tx-42")
	if err != nil || second {
		t.Fatalf("replayed delivery: (%v, %v), want (false, nil)", second, err)
	}
}
