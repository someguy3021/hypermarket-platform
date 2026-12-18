package cataloggrpc

// In-process wire tests for the gateway's catalog client: the real client
// dials a stub CatalogServiceServer over bufconn — listing, search with
// facets, banners, boost and the merchant write surface all run against
// the actual generated contract.

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
)

func stubProduct() *catalogv1.Product {
	return &catalogv1.Product{
		Id:       "794d59d0",
		Sku:      "HM-CPU-001",
		Title:    "Процессор Astral R7",
		Brand:    "Astral",
		Category: "Комплектующие ПК",
		Price:    &catalogv1.Money{MinorUnits: 2799000, CurrencyCode: "RUB"},
		ImageUrl: "/products/HM-CPU-001.svg",
		MerchantId: "m-1",
		BoostUntil: "2026-12-25T08:44:59Z",
		Attributes: []*catalogv1.ProductAttribute{{
			Key: "cores", Title: "Ядер", Value: &catalogv1.AttributeValue{
				Value: &catalogv1.AttributeValue_NumberValue{NumberValue: 8},
			},
			ValueDisplay: "8",
		}},
	}
}

type stubServer struct {
	catalogv1.UnimplementedCatalogServiceServer
	clicks   int64
	boostErr bool
}

func (s *stubServer) ListProducts(_ context.Context, req *catalogv1.ListProductsRequest) (*catalogv1.ListProductsResponse, error) {
	return &catalogv1.ListProductsResponse{
		Products:      []*catalogv1.Product{stubProduct()},
		NextPageToken: "tok",
	}, nil
}

func (s *stubServer) GetProduct(_ context.Context, _ *catalogv1.GetProductRequest) (*catalogv1.GetProductResponse, error) {
	return &catalogv1.GetProductResponse{Product: stubProduct()}, nil
}

func (s *stubServer) GetProductsBySkus(_ context.Context, _ *catalogv1.GetProductsBySkusRequest) (*catalogv1.GetProductsBySkusResponse, error) {
	return &catalogv1.GetProductsBySkusResponse{Products: []*catalogv1.Product{stubProduct()}}, nil
}

func (s *stubServer) ListCategories(_ context.Context, _ *catalogv1.ListCategoriesRequest) (*catalogv1.ListCategoriesResponse, error) {
	return &catalogv1.ListCategoriesResponse{Categories: []*catalogv1.Category{{
		Id: "c-1", Slug: "komplektuyushchie-pk", Title: "Комплектующие ПК",
		Children: []*catalogv1.Category{{Id: "c-2", Slug: "cpu", Title: "Процессоры"}},
	}}}, nil
}

func (s *stubServer) SearchProducts(_ context.Context, req *catalogv1.SearchProductsRequest) (*catalogv1.SearchProductsResponse, error) {
	if req.GetQuery() == "" {
		return nil, status.Error(codes.InvalidArgument, "query is required")
	}
	return &catalogv1.SearchProductsResponse{
		Products: []*catalogv1.Product{stubProduct()},
		Total:    1,
		Facets: []*catalogv1.Facet{{
			Key: "cores", Title: "Ядер",
			Values: []*catalogv1.FacetValue{{
				Value: &catalogv1.AttributeValue{
					Value: &catalogv1.AttributeValue_NumberValue{NumberValue: 8},
				},
				Label: "8", Count: 3,
			}},
		}},
	}, nil
}

func (s *stubServer) GetSimilar(_ context.Context, _ *catalogv1.GetSimilarRequest) (*catalogv1.GetSimilarResponse, error) {
	return &catalogv1.GetSimilarResponse{Products: []*catalogv1.Product{stubProduct()}}, nil
}

func (s *stubServer) GetMerchantByUser(_ context.Context, req *catalogv1.GetMerchantByUserRequest) (*catalogv1.GetMerchantByUserResponse, error) {
	return &catalogv1.GetMerchantByUserResponse{Merchant: &catalogv1.Merchant{
		Id: "m-1", Slug: "hypermarket", Title: "Hypermarket", Status: "active",
	}}, nil
}

func (s *stubServer) BoostProduct(_ context.Context, req *catalogv1.BoostProductRequest) (*catalogv1.BoostProductResponse, error) {
	if s.boostErr {
		return nil, status.Error(codes.NotFound, "not yours")
	}
	p := stubProduct()
	p.Id = req.GetProductId()
	return &catalogv1.BoostProductResponse{Product: p}, nil
}

func (s *stubServer) CreateBanner(_ context.Context, req *catalogv1.CreateBannerRequest) (*catalogv1.CreateBannerResponse, error) {
	return &catalogv1.CreateBannerResponse{Banner: &catalogv1.PromoBanner{
		Id: "b-1", MerchantId: req.GetMerchantId(), Title: req.GetTitle(),
		Subtitle: req.GetSubtitle(), CtaHref: req.GetCtaHref(),
		ColorFrom: req.GetColorFrom(), ColorTo: req.GetColorTo(), Active: true,
	}}, nil
}

func (s *stubServer) ListMerchantBanners(_ context.Context, _ *catalogv1.ListMerchantBannersRequest) (*catalogv1.ListMerchantBannersResponse, error) {
	return &catalogv1.ListMerchantBannersResponse{Banners: []*catalogv1.PromoBanner{{
		Id: "b-1", MerchantId: "m-1", Title: "Баннер", Active: true,
		Impressions: 10, Clicks: 3,
	}}}, nil
}

func (s *stubServer) ListActiveBanners(_ context.Context, _ *catalogv1.ListActiveBannersRequest) (*catalogv1.ListActiveBannersResponse, error) {
	return &catalogv1.ListActiveBannersResponse{Banners: []*catalogv1.PromoBanner{{
		Id: "b-1", Title: "Гипермаркет технологий", Active: true, Impressions: 11,
	}}}, nil
}

func (s *stubServer) TrackBannerClick(_ context.Context, _ *catalogv1.TrackBannerClickRequest) (*catalogv1.TrackBannerClickResponse, error) {
	s.clicks++
	return &catalogv1.TrackBannerClickResponse{Clicks: s.clicks}, nil
}

func (s *stubServer) CreateProduct(_ context.Context, req *catalogv1.CreateProductRequest) (*catalogv1.CreateProductResponse, error) {
	p := stubProduct()
	p.Sku = req.GetSku()
	p.Title = req.GetTitle()
	p.MerchantId = req.GetMerchantId()
	return &catalogv1.CreateProductResponse{Product: p}, nil
}

func (s *stubServer) UpdateProduct(_ context.Context, req *catalogv1.UpdateProductRequest) (*catalogv1.UpdateProductResponse, error) {
	p := stubProduct()
	p.Id = req.GetId()
	if req.GetPrice() != nil {
		p.Price = req.GetPrice()
	}
	return &catalogv1.UpdateProductResponse{Product: p}, nil
}

func (s *stubServer) ListMerchantProducts(_ context.Context, _ *catalogv1.ListMerchantProductsRequest) (*catalogv1.ListMerchantProductsResponse, error) {
	return &catalogv1.ListMerchantProductsResponse{
		Products: []*catalogv1.Product{stubProduct()}, NextPageToken: "mtok",
	}, nil
}

func clientOnStub(t *testing.T, stub *stubServer) *Client {
	t.Helper()

	server := grpc.NewServer()
	catalogv1.RegisterCatalogServiceServer(server, stub)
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

	return &Client{conn: conn, catalog: catalogv1.NewCatalogServiceClient(conn), timeout: 5 * time.Second}
}

func TestWireProductMapping(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	ctx := context.Background()

	// Single read maps attributes + merchant + boost.
	p, err := c.GetProduct(ctx, "794d59d0")
	if err != nil {
		t.Fatalf("GetProduct: %v", err)
	}
	if p.SKU != "HM-CPU-001" || p.MerchantID != "m-1" || p.BoostUntil == "" {
		t.Fatalf("product drifted: %+v", p)
	}
	if len(p.Attributes) != 1 || p.Attributes[0].Key != "cores" || p.Attributes[0].Display != "8" {
		t.Fatalf("attributes drifted: %+v", p.Attributes)
	}

	// Batch read and list ride the same mapping.
	page, err := c.ListProducts(ctx, viewcatalog.Query{Limit: 10, BoostFirst: true})
	if err != nil || len(page.Items) != 1 || page.NextCursor != "tok" {
		t.Fatalf("ListProducts: %+v err=%v", page, err)
	}
	batch, err := c.GetBySkus(ctx, []string{"HM-CPU-001"})
	if err != nil || len(batch) != 1 {
		t.Fatalf("GetBySkus: %v", err)
	}

	similar, err := c.Similar(ctx, "794d59d0", 5)
	if err != nil || len(similar) != 1 {
		t.Fatalf("Similar: %v", err)
	}
}

func TestWireCategories(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	cats, err := c.Categories(context.Background())
	if err != nil || len(cats) != 1 {
		t.Fatalf("Categories: %v", err)
	}
	if cats[0].Title != "Комплектующие ПК" || len(cats[0].Children) != 1 {
		t.Fatalf("tree drifted: %+v", cats[0])
	}
}

func TestWireSearchFacetsAndInvalid(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	ctx := context.Background()

	res, err := c.Search(ctx, viewcatalog.SearchQuery{
		QueryText: "коврики для ванны", Limit: 10,
		Filters: map[string]view.Value{"cores": {Kind: "number", Number: 8}},
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if res.Total != 1 || len(res.Items) != 1 {
		t.Fatalf("results drifted: %+v", res)
	}
	if len(res.Facets) != 1 || res.Facets[0].Key != "cores" ||
		res.Facets[0].Values[0].Count != 3 || res.Facets[0].Values[0].Value.Kind != "number" {
		t.Fatalf("facets drifted: %+v", res.Facets)
	}

	// An empty query is rejected upstream and maps to ErrInvalidQuery.
	if _, err := c.Search(ctx, viewcatalog.SearchQuery{Limit: 10}); err == nil {
		t.Fatal("empty query must error")
	}
}

func TestWireMerchantAndWrites(t *testing.T) {
	c := clientOnStub(t, &stubServer{})
	ctx := context.Background()

	m, err := c.GetMerchantByUser(ctx, "u-seller")
	if err != nil || m.ID != "m-1" || m.Title != "Hypermarket" {
		t.Fatalf("merchant: %+v err=%v", m, err)
	}

	created, err := c.CreateProduct(ctx, view.Product{
		SKU: "HM-NEW-001", Title: "Новая карточка", MerchantID: "m-1",
		Price: view.Money{MinorUnits: 100000, Currency: "RUB"},
	})
	if err != nil || created.SKU != "HM-NEW-001" || created.MerchantID != "m-1" {
		t.Fatalf("CreateProduct: %+v err=%v", created, err)
	}

	updated, err := c.UpdateProduct(ctx, view.Product{
		ID: "794d59d0", MerchantID: "m-1",
		Price: view.Money{MinorUnits: 3199000, Currency: "RUB"},
	})
	if err != nil || updated.Price.MinorUnits != 3199000 {
		t.Fatalf("UpdateProduct: %+v err=%v", updated, err)
	}

	merchantPage, err := c.ListByMerchant(ctx, "m-1", "", 10)
	if err != nil || len(merchantPage.Items) != 1 || merchantPage.NextCursor != "mtok" {
		t.Fatalf("ListByMerchant: %+v err=%v", merchantPage, err)
	}
}

func TestWireBoostAndBanners(t *testing.T) {
	stub := &stubServer{}
	c := clientOnStub(t, stub)
	ctx := context.Background()

	// Boost returns the fresh card.
	p, err := c.Boost(ctx, "794d59d0", "m-1", 7)
	if err != nil || p.ID != "794d59d0" {
		t.Fatalf("Boost: %+v err=%v", p, err)
	}
	// An ownership rejection surfaces as view.ErrNotFound (mapped upstream).
	stub.boostErr = true
	if _, err := c.Boost(ctx, "other", "m-1", 7); err == nil {
		t.Fatal("boost rejection must error")
	}
	stub.boostErr = false

	b, err := c.CreateBanner(ctx, view.Banner{
		MerchantID: "m-1", Title: "Баннер", Subtitle: "Хиты",
		CTAHref: "/", ColorFrom: "#4f46e5", ColorTo: "#7c3aed",
	})
	if err != nil || b.ID != "b-1" || !b.Active {
		t.Fatalf("CreateBanner: %+v err=%v", b, err)
	}

	own, err := c.ListMerchantBanners(ctx, "m-1")
	if err != nil || len(own) != 1 || own[0].Impressions != 10 || own[0].Clicks != 3 {
		t.Fatalf("ListMerchantBanners: %+v err=%v", own, err)
	}

	active, err := c.ListActiveBanners(ctx, 5)
	if err != nil || len(active) != 1 || active[0].Title != "Гипермаркет технологий" {
		t.Fatalf("ListActiveBanners: %+v err=%v", active, err)
	}

	// Two clicks — the counter grows on the wire.
	if _, err := c.TrackBannerClick(ctx, "b-1"); err != nil {
		t.Fatalf("click 1: %v", err)
	}
	n, err := c.TrackBannerClick(ctx, "b-1")
	if err != nil || n != 2 {
		t.Fatalf("click 2: %d err=%v", n, err)
	}
}
