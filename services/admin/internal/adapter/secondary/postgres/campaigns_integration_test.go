// Integration tests for the admin campaigns persistence. Set TEST_PG_DSN
// to enable (skipped otherwise); the suite applies the service's own
// migrations, so any empty database works.
package postgres

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/admin/internal/domain/campaign"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN is not set; integration test skipped")
	}
	return dsn
}

// newRepo migrates the scratch database and wipes the campaigns table.
func newRepo(t *testing.T) *CampaignRepository {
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
	repo := NewCampaignRepository(pool)
	if _, err := pool.Exec(context.Background(), `DELETE FROM campaigns`); err != nil {
		t.Fatalf("reset: %v", err)
	}
	return repo
}

// TestIntegrationCampaignLifecycle: create (roundtrip with timestamps and
// SKU list) -> list ordering -> SetActive/Get -> Delete -> all miss as
// ErrNotFound.
func TestIntegrationCampaignLifecycle(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	starts := time.Now().Add(-time.Hour).UTC()
	ends := time.Now().Add(time.Hour).UTC()
	created, err := repo.Create(ctx, campaign.Campaign{
		Name: "Сентябрь", DiscountPercent: 7, SKUs: []string{"HM-1", "HM-2"}, Active: false,
		StartsAt: &starts, EndsAt: &ends,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID == "" || created.Name != "Сентябрь" || created.DiscountPercent != 7 || len(created.SKUs) != 2 {
		t.Fatalf("created: %+v", created)
	}
	if created.StartsAt == nil || created.EndsAt == nil {
		t.Fatalf("time window lost: %+v", created)
	}

	items, err := repo.List(ctx)
	if err != nil || len(items) != 1 || items[0].ID != created.ID {
		t.Fatalf("list: (%d items, %v)", len(items), err)
	}

	if err := repo.SetActive(ctx, created.ID, true); err != nil {
		t.Fatalf("set active: %v", err)
	}
	got, err := repo.Get(ctx, created.ID)
	if err != nil || !got.Active {
		t.Fatalf("get after activation: (%+v, %v)", got, err)
	}

	// ActivePromotions: one promotion per requested SKU, only active
	// campaigns count.
	promos, err := repo.ActivePromotions(ctx, []string{"HM-1", "HM-2", "HM-unknown"}, time.Now())
	if err != nil {
		t.Fatalf("active promotions: %v", err)
	}
	if len(promos) != 2 {
		t.Fatalf("promotions: %d, want 2 (unknown SKU dropped)", len(promos))
	}

	if err := repo.Delete(ctx, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repo.Get(ctx, created.ID); err != campaign.ErrNotFound {
		t.Fatalf("get after delete: %v, want ErrNotFound", err)
	}
	if err := repo.SetActive(ctx, created.ID, true); err != campaign.ErrNotFound {
		t.Fatalf("set active after delete: %v, want ErrNotFound", err)
	}
	if err := repo.Delete(ctx, created.ID); err != campaign.ErrNotFound {
		t.Fatalf("double delete: %v, want ErrNotFound", err)
	}
}
