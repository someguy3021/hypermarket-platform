package postgres

// Integration tests for the S3/S7 merchant write surfaces: product
// create/update/list-by-merchant, boost and the self-serve banners.
// They need a real Postgres: set TEST_PG_DSN to enable. The suite relies
// on the migration state applied by the search suite's fixture (same
// scratch database, migrations self-applied there).

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

func TestIntegrationMerchantWrites(t *testing.T) {
	repo := integrationRepo(t)
	ctx := context.Background()

	// The official store exists from the seed migration.
	m, err := repo.GetMerchantByUser(ctx, "user-new")
	if err != nil || m.ID == "" {
		t.Fatalf("merchant claim: %+v err=%v", m, err)
	}

	sku := "HM-INT-M-" + time.Now().Format("150405")
	created, err := repo.Create(ctx, catalogProduct(sku, "Интеграционная карточка", m.ID))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID == "" || created.MerchantID != m.ID {
		t.Fatalf("created drifted: %+v", created)
	}

	// Duplicate SKU is rejected.
	if _, err := repo.Create(ctx, catalogProduct(sku, "Дубль", m.ID)); err == nil {
		t.Fatal("duplicate sku must be rejected")
	}

	// Update patches the price and stays merchant-scoped.
	created.Price = product.Money{MinorUnits: 3199000, Currency: "RUB"}
	updated, err := repo.Update(ctx, created)
	if err != nil || updated.Price.MinorUnits != 3199000 {
		t.Fatalf("update: %+v err=%v", updated, err)
	}

	// The official store adopts the whole seeded catalog — assert the
	// created card is served for its merchant, not an exact count.
	page, err := repo.List(ctx, catalog.ListQuery{MerchantID: m.ID, Limit: 50})
	if err != nil || len(page.Items) == 0 {
		t.Fatalf("list by merchant: %d items err=%v", len(page.Items), err)
	}
	found := false
	for _, p := range page.Items {
		if p.SKU == sku {
			found = true
		}
	}
	if !found {
		t.Fatalf("created card missing from the merchant listing (%d items)", len(page.Items))
	}

	// Boost from another merchant must not touch the card.
	other := taxonomy.Merchant{ID: "11111111-1111-1111-1111-111111111111"}
	if _, err := repo.Boost(ctx, created.ID, other.ID, 7); !errors.Is(err, product.ErrNotFound) {
		t.Fatalf("boost by a foreign merchant: %v", err)
	}
	boosted, err := repo.Boost(ctx, created.ID, m.ID, 7)
	if err != nil || boosted.BoostUntil == "" {
		t.Fatalf("boost: %+v err=%v", boosted, err)
	}
	// The read emits boost_until only while the promotion is live.
	if _, err := repo.Get(ctx, created.ID); err != nil {
		t.Fatalf("get after boost: %v", err)
	}
}

func TestIntegrationBannersSurface(t *testing.T) {
	repo := integrationRepo(t)
	ctx := context.Background()

	m, err := repo.GetMerchantByUser(ctx, "user-banner")
	if err != nil || m.ID == "" {
		t.Fatalf("merchant: %+v err=%v", m, err)
	}

	b, err := repo.CreateBanner(ctx, taxonomy.PromoBanner{
		MerchantID: m.ID, Title: "Баннер интеграции", Subtitle: "Хиты",
		CTAHref: "/", ColorFrom: "#4f46e5", ColorTo: "#7c3aed",
	})
	if err != nil || b.ID == "" || !b.Active {
		t.Fatalf("create banner: %+v err=%v", b, err)
	}

	own, err := repo.ListMerchantBanners(ctx, m.ID)
	if err != nil || len(own) == 0 {
		t.Fatalf("merchant banners: %d err=%v", len(own), err)
	}

	// One serve counts one impression.
	active, err := repo.ListActiveBanners(ctx, 10)
	if err != nil || len(active) == 0 {
		t.Fatalf("active banners: %d err=%v", len(active), err)
	}
	served := false
	for _, ab := range active {
		if ab.ID == b.ID {
			served = true
			if ab.Impressions < 1 {
				t.Fatalf("impression not counted: %+v", ab)
			}
		}
	}
	if !served {
		t.Fatal("the fresh banner must be served")
	}

	clicks, err := repo.TrackBannerClick(ctx, b.ID)
	if err != nil || clicks != 1 {
		t.Fatalf("click: %d err=%v", clicks, err)
	}
	clicks, err = repo.TrackBannerClick(ctx, b.ID)
	if err != nil || clicks != 2 {
		t.Fatalf("second click: %d err=%v", clicks, err)
	}
}

func catalogProduct(sku, title, merchantID string) product.Product {
	p, _ := product.New(
		uuid.NewString(), // the repo reuses a parseable id as the PK
		sku, title, "Описание интеграционной карточки", "Astral", "Комплектующие ПК",
		product.Money{MinorUnits: 2799000, Currency: "RUB"}, "",
	)
	p.MerchantID = merchantID
	return p
}
