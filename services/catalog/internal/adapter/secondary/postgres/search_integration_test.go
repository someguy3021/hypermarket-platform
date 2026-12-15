// Integration tests for the taxonomy search against a live Postgres with
// the pgvector extension. They apply the catalog migrations on a dedicated
// schema-free database and exercise the demo scenarios end to end.
//
// Postgres: set TEST_PG_DSN to enable (skipped otherwise).
//
//	TEST_PG_DSN=postgres://hm:hm-dev-password@localhost:5432/catalog?sslmode=disable \
//	  go test ./internal/adapter/secondary/postgres/ -run TestIntegration
package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

func integrationRepo(t *testing.T) *ProductRepository {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN is not set; integration test skipped")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := Migrate(ctx, dsn, "up", slog.Default()); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return NewProductRepository(pool, nil, slog.Default())
}

func findCategoryBySlug(t *testing.T, roots []taxonomy.Category, slug string) string {
	t.Helper()
	var walk func(nodes []taxonomy.Category) (string, bool)
	walk = func(nodes []taxonomy.Category) (string, bool) {
		for _, c := range nodes {
			if c.Slug == slug {
				return c.ID, true
			}
			if id, ok := walk(c.Children); ok {
				return id, true
			}
		}
		return "", false
	}
	id, ok := walk(roots)
	if !ok {
		t.Fatalf("category %q not found", slug)
	}
	return id
}

func TestIntegrationHybridSearchBathMats(t *testing.T) {
	repo := integrationRepo(t)
	ctx := context.Background()

	roots, err := repo.Categories(ctx)
	if err != nil {
		t.Fatalf("categories: %v", err)
	}
	bathMats := findCategoryBySlug(t, roots, "bath-mats")

	// The demo scenario: "коврики для ванны" must reach the bath mats via
	// russian stemming ("коврики"→"коврик", "ванны"→"ванн").
	res, err := repo.Search(ctx, catalog.SearchQuery{
		Query:      "коврики для ванны",
		CategoryID: bathMats,
		Limit:      10,
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if res.Total < 4 || len(res.Items) < 4 {
		t.Fatalf("bath mats not found: total=%d items=%d", res.Total, len(res.Items))
	}
	for _, p := range res.Items {
		if p.Attributes == nil || p.Attributes["material"].String == "" {
			t.Fatalf("product %s missing material attribute: %+v", p.SKU, p.Attributes)
		}
	}

	// Facet filter narrows by material.
	res, err = repo.Search(ctx, catalog.SearchQuery{
		Query:      "коврики",
		CategoryID: bathMats,
		Filters:    map[string]taxonomy.AttributeValue{"material": taxonomy.NewStringValue("ПВХ")},
		Limit:      10,
	})
	if err != nil {
		t.Fatalf("filtered search: %v", err)
	}
	if res.Total != 2 {
		t.Fatalf("want 2 ПВХ mats, got %d", res.Total)
	}

	// Facets aggregate the scope with each facet's own filter removed.
	var materialFacet *catalog.Facet
	for i := range res.Facets {
		if res.Facets[i].Key == "material" {
			materialFacet = &res.Facets[i]
		}
	}
	if materialFacet == nil {
		t.Fatal("material facet missing")
	}
	if len(materialFacet.Values) < 2 {
		t.Fatalf("material facet should offer >1 option, got %+v", materialFacet.Values)
	}
}

func TestIntegrationFacetsAndPagination(t *testing.T) {
	repo := integrationRepo(t)
	ctx := context.Background()

	roots, err := repo.Categories(ctx)
	if err != nil {
		t.Fatalf("categories: %v", err)
	}
	gpu := findCategoryBySlug(t, roots, "gpu")

	res, err := repo.Search(ctx, catalog.SearchQuery{CategoryID: gpu, Limit: 2})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if res.Total != 5 {
		t.Fatalf("want 5 GPUs, got %d", res.Total)
	}
	if res.NextCursor == "" {
		t.Fatal("page 1 of 2 must carry a next cursor")
	}
	offset, err := catalog.DecodeSearchOffset(res.NextCursor)
	if err != nil || offset != 2 {
		t.Fatalf("cursor offset: %d err %v", offset, err)
	}
	page2, err := repo.Search(ctx, catalog.SearchQuery{CategoryID: gpu, Limit: 2, Offset: offset})
	if err != nil {
		t.Fatalf("page 2: %v", err)
	}
	if len(page2.Items) == 0 {
		t.Fatal("page 2 empty")
	}

	// PCIe facet: two 4.0 GPUs and one 5.0 GPU at minimum.
	var pcieFacet *catalog.Facet
	for i := range res.Facets {
		if res.Facets[i].Key == "pcie" {
			pcieFacet = &res.Facets[i]
		}
	}
	if pcieFacet == nil {
		t.Fatal("pcie facet missing")
	}

	// Attribute filter across the category.
	res, err = repo.Search(ctx, catalog.SearchQuery{
		CategoryID: gpu,
		Filters:    map[string]taxonomy.AttributeValue{"pcie": taxonomy.NewStringValue("PCIe 5.0")},
		Limit:      10,
	})
	if err != nil {
		t.Fatalf("pcie filter: %v", err)
	}
	if res.Total != 1 {
		t.Fatalf("want exactly 1 PCIe 5.0 GPU, got %d", res.Total)
	}
}

func TestIntegrationUnknownFilterIsInvalid(t *testing.T) {
	repo := integrationRepo(t)
	ctx := context.Background()

	roots, err := repo.Categories(ctx)
	if err != nil {
		t.Fatalf("categories: %v", err)
	}
	cpu := findCategoryBySlug(t, roots, "cpu")

	_, err = repo.Search(ctx, catalog.SearchQuery{
		CategoryID: cpu,
		Filters:    map[string]taxonomy.AttributeValue{"nonexistent": taxonomy.NewStringValue("x")},
	})
	if err == nil {
		t.Fatal("unknown filter key: want error")
	}
	_, err = repo.Search(ctx, catalog.SearchQuery{
		CategoryID: cpu,
		Filters:    map[string]taxonomy.AttributeValue{"socket": taxonomy.NewStringValue("SPGA999")},
	})
	if err == nil {
		t.Fatal("bad enum value: want error")
	}
	if _, err := repo.Search(ctx, catalog.SearchQuery{CategoryID: "00000000-0000-0000-0000-000000000000"}); err == nil {
		t.Fatal("unknown category: want error")
	}
}

func TestIntegrationPriceBounds(t *testing.T) {
	repo := integrationRepo(t)
	ctx := context.Background()

	roots, err := repo.Categories(ctx)
	if err != nil {
		t.Fatalf("categories: %v", err)
	}
	psu := findCategoryBySlug(t, roots, "psu")

	min := fmt.Sprintf("%d", 400000)
	_ = min
	res, err := repo.Search(ctx, catalog.SearchQuery{
		CategoryID: psu,
		PriceMin:   &product.Money{MinorUnits: 600000, Currency: "RUB"},
		Limit:      10,
	})
	if err != nil {
		t.Fatalf("price search: %v", err)
	}
	// 750 and 1000 W PSUs are above 6000.00 ₽; 550/650 are below.
	if res.Total != 2 {
		t.Fatalf("want 2 PSUs above 6000.00 RUB, got %d", res.Total)
	}
}
