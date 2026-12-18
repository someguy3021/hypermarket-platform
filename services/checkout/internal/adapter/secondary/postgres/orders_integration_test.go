// Integration tests for the checkout orders/outbox persistence. They need a
// real Postgres: set TEST_PG_DSN to enable (skipped otherwise). The suite
// applies the service's own migrations first, so any empty database works.
//
//	TEST_PG_DSN=postgres://hm:hm-dev-password@localhost:5432/orders?sslmode=disable \
//	    go test ./internal/adapter/secondary/postgres/ -run TestIntegration
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/domain/order"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN is not set; integration test skipped")
	}
	return dsn
}

// newTestPool connects, applies the embedded migrations and wipes the
// checkout tables, so each test starts from an empty schema.
func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := testDSN(t)
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := Migrate(context.Background(), dsn, "up", slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	for _, q := range []string{`DELETE FROM outbox`, `DELETE FROM order_items`, `DELETE FROM orders`} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("reset: %v: %v", q, err)
		}
	}
	return pool
}

// seededOrder builds a two-line pending order with a unique idempotency key.
func seededOrder(userID string) (order.Order, string) {
	o := order.Order{
		ID:     uuid.NewString(),
		UserID: userID,
		Status: order.StatusPending,
		Items: []order.Item{
			{SKU: "SKU-A", Title: "Ноутбук", Quantity: 1, UnitPrice: order.Money{MinorUnits: 89990, Currency: "RUB"}},
			{SKU: "SKU-B", Title: "Мышь", Quantity: 2, UnitPrice: order.Money{MinorUnits: 1990, Currency: "RUB"}, DiscountPercent: 10, CampaignID: "camp-1"},
		},
		Total: order.Money{MinorUnits: 93970, Currency: "RUB"},
	}
	return o, uuid.NewString()
}

func TestIntegrationOrderCreateGetRoundtrip(t *testing.T) {
	repo := NewOrderRepository(newTestPool(t))
	o, key := seededOrder("user-1")

	if err := repo.Create(context.Background(), o, key); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := repo.Get(context.Background(), o.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.ID != o.ID || got.UserID != o.UserID || got.Status != order.StatusPending {
		t.Fatalf("order header mismatch: %+v", got)
	}
	if got.Total.MinorUnits != o.Total.MinorUnits || got.Total.Currency != o.Total.Currency {
		t.Fatalf("total mismatch: %+v", got.Total)
	}
	if len(got.Items) != 2 {
		t.Fatalf("want 2 items, got %d", len(got.Items))
	}
	if got.Items[1].DiscountPercent != 10 || got.Items[1].CampaignID != "camp-1" ||
		got.Items[1].UnitPrice.MinorUnits != 1990 {
		t.Fatalf("item snapshot mismatch: %+v", got.Items[1])
	}

	if _, err := repo.Get(context.Background(), uuid.NewString()); err != order.ErrNotFound {
		t.Fatalf("unknown id: want ErrNotFound, got %v", err)
	}
	if _, err := repo.Get(context.Background(), "not-a-uuid"); err != order.ErrNotFound {
		t.Fatalf("bad uuid: want ErrNotFound, got %v", err)
	}
}

func TestIntegrationOrderCreateIdempotency(t *testing.T) {
	repo := NewOrderRepository(newTestPool(t))
	o, key := seededOrder("user-1")
	ctx := context.Background()

	if err := repo.Create(ctx, o, key); err != nil {
		t.Fatalf("first create: %v", err)
	}
	// Same idempotency key, different order id: the unique constraint must
	// reject the retry, no matter the payload.
	other := o
	other.ID = uuid.NewString()
	if err := repo.Create(ctx, other, key); err != checkout.ErrDuplicateIdempotencyKey {
		t.Fatalf("duplicate create: want ErrDuplicateIdempotencyKey, got %v", err)
	}

	found, ok, err := repo.FindByIdempotencyKey(ctx, key)
	if err != nil || !ok {
		t.Fatalf("find by key: ok=%v err=%v", ok, err)
	}
	if found.ID != o.ID {
		t.Fatalf("found wrong order: %s", found.ID)
	}
	if _, ok, err := repo.FindByIdempotencyKey(ctx, uuid.NewString()); ok || err != nil {
		t.Fatalf("unknown key: ok=%v err=%v", ok, err)
	}
}

func TestIntegrationOrderSaveStatus(t *testing.T) {
	repo := NewOrderRepository(newTestPool(t))
	o, key := seededOrder("user-1")
	ctx := context.Background()

	if err := repo.Create(ctx, o, key); err != nil {
		t.Fatalf("create: %v", err)
	}

	o.Status = order.StatusFailed
	o.FailureReason = order.FailureInsufficientStock
	o.PaymentTxID = "tx-42"
	o.Insufficient = []order.Insufficient{{SKU: "SKU-A", Requested: 3, Available: 1}}
	if err := repo.SaveStatus(ctx, o); err != nil {
		t.Fatalf("save status: %v", err)
	}

	got, err := repo.Get(ctx, o.ID)
	if err != nil {
		t.Fatalf("get after save: %v", err)
	}
	if got.Status != order.StatusFailed || got.FailureReason != order.FailureInsufficientStock ||
		got.PaymentTxID != "tx-42" {
		t.Fatalf("status fields mismatch: %+v", got)
	}
	if len(got.Insufficient) != 1 || got.Insufficient[0].SKU != "SKU-A" ||
		got.Insufficient[0].Available != 1 {
		t.Fatalf("insufficient mismatch: %+v", got.Insufficient)
	}

	// Clearing the failure payload must clear it in the database too.
	o.FailureReason, o.PaymentTxID, o.Insufficient = "", "", nil
	if err := repo.SaveStatus(ctx, o); err != nil {
		t.Fatalf("save cleared status: %v", err)
	}
	got, err = repo.Get(ctx, o.ID)
	if err != nil {
		t.Fatalf("get after clear: %v", err)
	}
	if got.FailureReason != "" || got.PaymentTxID != "" || got.Insufficient != nil {
		t.Fatalf("cleared fields persisted: %+v", got)
	}
}

func TestIntegrationOrderListPagination(t *testing.T) {
	repo := NewOrderRepository(newTestPool(t))
	ctx := context.Background()

	const total = 5
	want := make(map[string]bool, total)
	for i := 0; i < total; i++ {
		user := "user-1"
		if i%2 == 1 {
			user = "user-2"
		}
		o, key := seededOrder(user)
		if err := repo.Create(ctx, o, key); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
		want[o.ID] = true
	}

	// Walk the whole keyset page by page and collect ids.
	seen := make(map[string]bool)
	cursor := ""
	for page := 0; page < total+2; page++ {
		orders, next, err := repo.ListOrders(ctx, "", cursor, 2)
		if err != nil {
			t.Fatalf("list page %d: %v", page, err)
		}
		if len(orders) == 0 && next == "" {
			break
		}
		if len(orders) > 2 {
			t.Fatalf("page %d: got %d orders, limit is 2", page, len(orders))
		}
		for _, o := range orders {
			if !want[o.ID] || seen[o.ID] {
				t.Fatalf("page %d: unexpected or duplicated order %s", page, o.ID)
			}
			if len(o.Items) == 0 {
				t.Fatalf("page %d: order %s has no items attached", page, o.ID)
			}
			seen[o.ID] = true
		}
		cursor = next
		if next == "" {
			break
		}
	}
	if len(seen) != total {
		t.Fatalf("walked %d of %d orders", len(seen), total)
	}

	// The per-user filter narrows the walk to that user's orders.
	seen1 := make(map[string]bool)
	cursor = ""
	for {
		orders, next, err := repo.ListOrders(ctx, "user-1", cursor, 10)
		if err != nil {
			t.Fatalf("user list: %v", err)
		}
		for _, o := range orders {
			seen1[o.ID] = true
		}
		cursor = next
		if next == "" {
			break
		}
	}
	if len(seen1) < 1 || len(seen1) > 3 {
		t.Fatalf("user-1 walk got %d orders (want 2-3)", len(seen1))
	}

	// A malformed cursor is a client error, not an internal one.
	if _, _, err := repo.ListOrders(ctx, "", "broken-cursor", 2); !errors.Is(err, checkout.ErrInvalidQuery) {
		t.Fatalf("bad cursor: want ErrInvalidQuery, got %v", err)
	}
}

func TestIntegrationOutboxLifecycle(t *testing.T) {
	repo := NewOutboxRepository(newTestPool(t))
	ctx := context.Background()

	events := []checkout.OutboxEvent{
		{AggregateID: "order-1", EventType: "order.created", Payload: []byte(`{"k":1}`)},
		{AggregateID: "order-2", EventType: "order.created", Payload: []byte(`{"k":2}`)},
	}
	for _, ev := range events {
		if err := repo.Insert(ctx, ev); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}

	rows, err := repo.FetchUnpublished(ctx, 10)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(rows) != 2 || rows[0].Event.AggregateID != "order-1" || rows[1].Event.AggregateID != "order-2" {
		t.Fatalf("fetch mismatch: %+v", rows)
	}
	if rows[0].Event.EventType != "order.created" {
		t.Fatalf("event type mismatch: %+v", rows[0].Event)
	}
	// payload is a jsonb column: compare semantically, the server canonicalises
	// the stored text (`{"k":1}` comes back as `{"k": 1}`).
	var payload map[string]int
	if err := json.Unmarshal(rows[0].Event.Payload, &payload); err != nil {
		t.Fatalf("payload not json: %v (%s)", err, rows[0].Event.Payload)
	}
	if payload["k"] != 1 {
		t.Fatalf("payload field mismatch: %v", payload)
	}

	ids := []int64{rows[0].RowID, rows[1].RowID}
	if err := repo.MarkPublished(ctx, ids); err != nil {
		t.Fatalf("mark published: %v", err)
	}
	if more, err := repo.FetchUnpublished(ctx, 10); err != nil || len(more) != 0 {
		t.Fatalf("fetch after publish: %v rows=%d", err, len(more))
	}
	// Re-marking consumed rows is a caller bug: the affected-rows check must
	// reject it instead of silently succeeding.
	if err := repo.MarkPublished(ctx, ids); err == nil {
		t.Fatal("re-mark published rows must fail")
	}
}

func TestIntegrationSellerFinanceShippingPromoPickup(t *testing.T) {
	pool := newTestPool(t)
	repo := NewOrderRepository(pool)
	ctx := context.Background()

	// Seed a paid order with a merchant line and the commission snapshot.
	o, key := seededOrder("user-fin")
	for i := range o.Items {
		o.Items[i].MerchantID = "m-fin"
		o.Items[i].CommissionPercent = 15.0
		o.Items[i].PlatformFeeMinor = (int64(o.Items[i].UnitPrice.MinorUnits) * int64(o.Items[i].Quantity) * 15) / 100
	}
	if err := repo.Create(ctx, o, key); err != nil {
		t.Fatalf("seed: %v", err)
	}
	o.Status = order.StatusPaid
	if err := repo.SaveStatus(ctx, o); err != nil {
		t.Fatalf("pay: %v", err)
	}

	// SellerFinance: the line carries the frozen snapshot, totals sum it.
	lines, totals, next, err := repo.SellerFinance(ctx, "m-fin", "", 10)
	if err != nil {
		t.Fatalf("finance: %v", err)
	}
	if len(lines) != 2 || next != "" {
		t.Fatalf("finance lines: %d next=%q", len(lines), next)
	}
	for _, l := range lines {
		if l.CommissionPercent != 15 || l.FeeMinor <= 0 || l.PayoutMinor != l.RevenueMinor-l.FeeMinor {
			t.Fatalf("finance line drifted: %+v", l)
		}
	}
	if totals.RevenueMinor <= 0 || totals.FeesMinor <= 0 || totals.PaidLines != 2 {
		t.Fatalf("totals drifted: %+v", totals)
	}
	// The wrong merchant sees nothing.
	if lines2, _, _, err := repo.SellerFinance(ctx, "m-other", "", 10); err != nil || len(lines2) != 0 {
		t.Fatalf("other merchant finance: %+v err=%v", lines2, err)
	}

	// FBS transitions persist and read back.
	if _, err := repo.SetLineShipping(ctx, o.ID, "SKU-A", "m-fin", "collecting"); err != nil {
		t.Fatalf("set shipping: %v", err)
	}
	line, err := repo.GetLineShipping(ctx, o.ID, "SKU-A", "m-fin")
	if err != nil || line.Status != "collecting" {
		t.Fatalf("get shipping: %+v err=%v", line, err)
	}

	// Promo: the seeded code resolves; an unknown code does not.
	percent, found, err := repo.PromoDiscount(ctx, "OZON10")
	if err != nil || !found || percent <= 0 {
		t.Fatalf("promo OZON10: percent=%d found=%v err=%v", percent, found, err)
	}
	if _, found, _ := repo.PromoDiscount(ctx, "NO-SUCH-CODE"); found {
		t.Fatal("unknown code must not resolve")
	}

	// Pickup points: the seeded network serves the picker.
	points, err := repo.PickupPoints(ctx, "")
	if err != nil || len(points) == 0 {
		t.Fatalf("pickup points: %d err=%v", len(points), err)
	}
}
