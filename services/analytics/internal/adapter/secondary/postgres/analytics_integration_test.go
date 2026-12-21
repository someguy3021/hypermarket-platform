// Integration tests for analytics persistence: delivery-id dedupe and
// daily aggregates. Set TEST_PG_DSN to enable (skipped otherwise); the
// suite applies the service's own migrations, so any empty database works.
package postgres

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/analytics/internal/usecase/analytics"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN is not set; integration test skipped")
	}
	return dsn
}

// newRepo migrates the scratch database and wipes analytics tables.
func newRepo(t *testing.T) *Repository {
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
	repo := NewRepository(pool)
	for _, q := range []string{`DELETE FROM order_events_ingested`, `DELETE FROM analytics_daily`} {
		if _, err := repo.pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("reset: %v: %v", q, err)
		}
	}
	return repo
}

// TestIntegrationIngestDedupesAndAggregates: the same delivery id ingests
// once; totals accumulate per status across events.
func TestIntegrationIngestDedupesAndAggregates(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	at := time.Now().UTC()
	e := analytics.IngestEvent{
		DeliveryID: "k6-1-0", OrderID: "o-1", Status: "paid",
		TotalMinor: 93970, OccurredAt: at,
	}

	first, err := repo.Ingest(ctx, e)
	if err != nil || !first {
		t.Fatalf("first ingest: (%v, %v)", first, err)
	}
	second, err := repo.Ingest(ctx, e)
	if err != nil || second {
		t.Fatalf("replayed ingest: (%v, %v), want (false, nil)", second, err)
	}

	// A different delivery, same status: the aggregate accumulates.
	other := e
	other.DeliveryID = "k6-1-1"
	other.TotalMinor = 2990
	if _, err := repo.Ingest(ctx, other); err != nil {
		t.Fatalf("second event ingest: %v", err)
	}
	// A different status lands in its own bucket.
	cancelled := e
	cancelled.DeliveryID = "k6-1-2"
	cancelled.Status = "cancelled"
	if _, err := repo.Ingest(ctx, cancelled); err != nil {
		t.Fatalf("cancelled ingest: %v", err)
	}

	stats, err := repo.Totals(ctx)
	if err != nil {
		t.Fatalf("totals: %v", err)
	}
	if stats.OrdersTotal != 3 || stats.RevenueMinorTot != 93970+2990+93970 {
		t.Fatalf("totals: orders=%d revenue=%d", stats.OrdersTotal, stats.RevenueMinorTot)
	}
	if stats.ByStatus["paid"] != 2 || stats.ByStatus["cancelled"] != 1 {
		t.Fatalf("by status: %+v", stats.ByStatus)
	}
	if stats.RevenueByStatus["paid"] != 96960 || stats.RevenueByStatus["cancelled"] != 93970 {
		t.Fatalf("revenue by status: %+v", stats.RevenueByStatus)
	}
}
