package grpcapi

// In-process gRPC tests for the catalog primary adapter: the real server
// (usecase service over a fake repository) serves real client stubs over
// bufconn — listing, search, merchant writes, banners, boost all run
// against the generated contract.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

func testProduct(id, sku string) product.Product {
	p, _ := product.New(id, sku, "Процессор Astral R7", "8 ядер", "Astral",
		"Комплектующие ПК", product.Money{MinorUnits: 2799000, Currency: "RUB"},
		"/products/HM-CPU-001.svg")
	return p
}

// fakeRepo implements catalog.Repository over an in-memory product map.
type fakeRepo struct {
	mu       sync.Mutex
	sequence uint64
	products map[string]product.Product // by id
	boosted  string                     // product id last boosted
	banners  []taxonomy.PromoBanner
	clicks   int64
}

func newFakeRepo() *fakeRepo {
	r := &fakeRepo{products: map[string]product.Product{}}
	for _, p := range []product.Product{
		testProduct("794d59d0-0000-0000-0000-000000000001", "HM-CPU-001"),
		testProduct("794d59d0-0000-0000-0000-000000000002", "HM-CPU-002"),
	} {
		r.products[p.ID] = p
	}
	return r
}

func (f *fakeRepo) List(_ context.Context, q catalog.ListQuery) (catalog.Page, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items := make([]product.Product, 0, len(f.products))
	for _, p := range f.products {
		items = append(items, p)
	}
	return catalog.Page{Items: items, NextCursor: "tok"}, nil
}

func (f *fakeRepo) Get(_ context.Context, id string) (product.Product, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.products[id]
	if !ok {
		return product.Product{}, product.ErrNotFound
	}
	return p, nil
}

func (f *fakeRepo) GetBySkus(_ context.Context, _ []string) ([]product.Product, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]product.Product, 0, len(f.products))
	for _, p := range f.products {
		out = append(out, p)
	}
	return out, nil
}

func (f *fakeRepo) Categories(_ context.Context) ([]taxonomy.Category, error) {
	return []taxonomy.Category{{ID: "c-1", Slug: "komplektuyushchie-pk", Title: "Комплектующие ПК"}}, nil
}

func (f *fakeRepo) Search(_ context.Context, _ catalog.SearchQuery) (catalog.SearchResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items := make([]product.Product, 0, len(f.products))
	for _, p := range f.products {
		items = append(items, p)
	}
	return catalog.SearchResult{
		Items: items, Total: int64(len(items)),
		Facets: []catalog.Facet{{
			Key: "cores", Title: "Ядер",
			Values: []catalog.FacetValue{{
				Value: taxonomy.AttributeValue{Kind: "number", Number: 8},
				Label: "8", Count: 2,
			}},
		}},
	}, nil
}

func (f *fakeRepo) Similar(_ context.Context, id string, _ int) ([]product.Product, error) {
	if _, ok := f.products[id]; !ok {
		return nil, product.ErrNotFound
	}
	return []product.Product{testProduct("sim-1", "HM-CPU-002")}, nil
}

func (f *fakeRepo) GetMerchantByUser(_ context.Context, _ string) (taxonomy.Merchant, error) {
	return taxonomy.Merchant{ID: "m-1", Slug: "hypermarket", Title: "Hypermarket", Status: "active"}, nil
}

func (f *fakeRepo) Create(_ context.Context, p product.Product) (product.Product, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// The real INSERT generates the uuid server-side (RETURNING id) —
	// mirror that: the API contract hands the fresh card back with its id.
	if p.ID == "" {
		p.ID = fmt.Sprintf("%032x", f.sequence)
		f.sequence++
	}
	f.products[p.ID] = p
	return p, nil
}

func (f *fakeRepo) Update(_ context.Context, p product.Product) (product.Product, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.products[p.ID]; !ok {
		return product.Product{}, product.ErrNotFound
	}
	f.products[p.ID] = p
	return p, nil
}

func (f *fakeRepo) Boost(_ context.Context, productID, _ string, _ int) (product.Product, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.products[productID]
	if !ok {
		return product.Product{}, product.ErrNotFound
	}
	f.boosted = productID
	return p, nil
}

func (f *fakeRepo) CreateBanner(_ context.Context, b taxonomy.PromoBanner) (taxonomy.PromoBanner, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b.ID = "b-1"
	b.Active = true
	f.banners = append(f.banners, b)
	return b, nil
}

func (f *fakeRepo) ListMerchantBanners(_ context.Context, _ string) ([]taxonomy.PromoBanner, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.banners, nil
}

func (f *fakeRepo) ListActiveBanners(_ context.Context, _ int) ([]taxonomy.PromoBanner, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.banners, nil
}

func (f *fakeRepo) TrackBannerClick(_ context.Context, _ string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clicks++
	return f.clicks, nil
}

func bufconnCatalogClient(t *testing.T) catalogv1.CatalogServiceClient {
	t.Helper()

	svc := catalog.NewService(newFakeRepo(), nil)
	server := grpc.NewServer()
	catalogv1.RegisterCatalogServiceServer(server, NewServer(svc, slog.New(slog.NewTextHandler(io.Discard, nil))))
	lis := bufconn.Listen(128 * 1024)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(_ context.Context, _ string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc client: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return catalogv1.NewCatalogServiceClient(conn)
}

func TestBufconnCatalogReadSurface(t *testing.T) {
	client := bufconnCatalogClient(t)
	ctx := context.Background()

	page, err := client.ListProducts(ctx, &catalogv1.ListProductsRequest{PageSize: 10})
	if err != nil || len(page.GetProducts()) != 2 || page.GetNextPageToken() != "tok" {
		t.Fatalf("ListProducts: %v err=%v", page.GetProducts(), err)
	}

	p, err := client.GetProduct(ctx, &catalogv1.GetProductRequest{Id: "794d59d0-0000-0000-0000-000000000001"})
	if err != nil || p.GetProduct().GetSku() != "HM-CPU-001" {
		t.Fatalf("GetProduct: %v err=%v", p.GetProduct(), err)
	}

	batch, err := client.GetProductsBySkus(ctx, &catalogv1.GetProductsBySkusRequest{Skus: []string{"HM-CPU-001"}})
	if err != nil || len(batch.GetProducts()) != 2 {
		t.Fatalf("GetProductsBySkus: %v err=%v", batch, err)
	}

	cats, err := client.ListCategories(ctx, &catalogv1.ListCategoriesRequest{})
	if err != nil || len(cats.GetCategories()) != 1 {
		t.Fatalf("ListCategories: %v err=%v", cats, err)
	}

	res, err := client.SearchProducts(ctx, &catalogv1.SearchProductsRequest{Query: "процессор", PageSize: 10})
	if err != nil || res.GetTotal() != 2 || len(res.GetFacets()) != 1 {
		t.Fatalf("SearchProducts: %v err=%v", res, err)
	}
	if res.GetFacets()[0].GetValues()[0].GetCount() != 2 {
		t.Fatalf("facet values drifted: %v", res.GetFacets())
	}

	sim, err := client.GetSimilar(ctx, &catalogv1.GetSimilarRequest{Id: "794d59d0-0000-0000-0000-000000000001"})
	if err != nil || len(sim.GetProducts()) != 1 {
		t.Fatalf("GetSimilar: %v err=%v", sim, err)
	}

	// Unknown product maps to NotFound.
	if _, err := client.GetProduct(ctx, &catalogv1.GetProductRequest{Id: "missing"}); err == nil {
		t.Fatal("unknown product must error")
	}
	_ = errors.Is
	_ = fmt.Sprint
}

func TestBufconnCatalogWriteSurface(t *testing.T) {
	client := bufconnCatalogClient(t)
	ctx := context.Background()

	created, err := client.CreateProduct(ctx, &catalogv1.CreateProductRequest{
		Sku: "HM-NEW-001", Title: "Новая карточка", MerchantId: "m-1",
		Price: &catalogv1.Money{MinorUnits: 100000, CurrencyCode: "RUB"},
	})
	if err != nil || created.GetProduct().GetSku() != "HM-NEW-001" {
		t.Fatalf("CreateProduct: %v err=%v", created.GetProduct(), err)
	}

	updated, err := client.UpdateProduct(ctx, &catalogv1.UpdateProductRequest{
		Id:         created.GetProduct().GetId(),
		MerchantId: "m-1",
		Title:      "Обновлённая карточка",
		Price:      &catalogv1.Money{MinorUnits: 120000, CurrencyCode: "RUB"},
	})
	if err != nil || updated.GetProduct().GetTitle() != "Обновлённая карточка" {
		t.Fatalf("UpdateProduct: %v err=%v", updated.GetProduct(), err)
	}

	boosted, err := client.BoostProduct(ctx, &catalogv1.BoostProductRequest{
		ProductId: created.GetProduct().GetId(), MerchantId: "m-1", Days: 7,
	})
	if err != nil || boosted.GetProduct().GetId() != created.GetProduct().GetId() {
		t.Fatalf("BoostProduct: %v err=%v", boosted.GetProduct(), err)
	}

	m, err := client.GetMerchantByUser(ctx, &catalogv1.GetMerchantByUserRequest{UserId: "u-seller"})
	if err != nil || m.GetMerchant().GetSlug() != "hypermarket" {
		t.Fatalf("GetMerchantByUser: %v err=%v", m.GetMerchant(), err)
	}
}

func TestBufconnCatalogBanners(t *testing.T) {
	client := bufconnCatalogClient(t)
	ctx := context.Background()

	b, err := client.CreateBanner(ctx, &catalogv1.CreateBannerRequest{
		MerchantId: "m-1", Title: "Баннер",
	})
	if err != nil || !b.GetBanner().GetActive() {
		t.Fatalf("CreateBanner: %v err=%v", b.GetBanner(), err)
	}

	own, err := client.ListMerchantBanners(ctx, &catalogv1.ListMerchantBannersRequest{MerchantId: "m-1"})
	if err != nil || len(own.GetBanners()) != 1 {
		t.Fatalf("ListMerchantBanners: %v err=%v", own, err)
	}

	active, err := client.ListActiveBanners(ctx, &catalogv1.ListActiveBannersRequest{Limit: 5})
	if err != nil || len(active.GetBanners()) != 1 {
		t.Fatalf("ListActiveBanners: %v err=%v", active, err)
	}

	if _, err := client.TrackBannerClick(ctx, &catalogv1.TrackBannerClickRequest{BannerId: "b-1"}); err != nil {
		t.Fatalf("TrackBannerClick: %v", err)
	}
	n, err := client.TrackBannerClick(ctx, &catalogv1.TrackBannerClickRequest{BannerId: "b-1"})
	if err != nil || n.GetClicks() != 2 {
		t.Fatalf("clicks: %d err=%v", n.GetClicks(), err)
	}
}
