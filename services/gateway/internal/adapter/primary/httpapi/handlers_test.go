package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewauth"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcart"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewreviews"
)

type fakePort struct {
	page    viewcatalog.Page
	err     error
	banners []view.Banner
	// call counters: the q/category_id switch must route to Search, never
	// to ListProducts, and plain browsing the other way round.
	listCalls   int
	searchCalls int
}

func (f *fakePort) Categories(_ context.Context) ([]view.Category, error) {
	return []view.Category{{ID: "c-1", Slug: "headphones", Title: "Наушники"}}, nil
}

func (f *fakePort) ListProducts(_ context.Context, _ viewcatalog.Query) (viewcatalog.Page, error) {
	f.listCalls++
	return f.page, f.err
}

func (f *fakePort) Search(_ context.Context, _ viewcatalog.SearchQuery) (viewcatalog.SearchPage, error) {
	f.searchCalls++
	if f.err != nil {
		return viewcatalog.SearchPage{}, f.err
	}
	return viewcatalog.SearchPage{Items: f.page.Items, Total: int64(len(f.page.Items))}, nil
}

func (f *fakePort) GetProduct(_ context.Context, _ string) (view.Product, error) {
	if f.err != nil {
		return view.Product{}, f.err
	}
	return f.page.Items[0], nil
}

type fakeCheckoutPort struct {
	order view.Order
	err   error
	// Scriptable seller cabinet data.
	stats    viewcheckout.SellerStats
	orders   []viewcheckout.SellerOrder
	finances viewcheckout.FinanceReport
	shipping viewcheckout.ShippingLine
	// Scriptable buyer surface.
	pickups []viewcheckout.PickupPoint
	coSkus  []string
}

func (f *fakeCheckoutPort) GetMyStats() viewcheckout.SellerStats { return f.stats }

func (f *fakeCheckoutPort) ListOrders(_ context.Context, _, _ string, _ int) (viewcheckout.OrderPage, error) {
	return viewcheckout.OrderPage{Orders: []view.Order{f.order}}, f.err
}

func (f *fakeCheckoutPort) CreateOrder(_ context.Context, _ viewcheckout.CreateCmd) (view.Order, error) {
	return f.order, f.err
}

func (f *fakeCheckoutPort) FrequentlyTogether(_ context.Context, _ string, _ int) ([]string, error) {
	return f.coSkus, nil
}

func (f *fakeCheckoutPort) Cancel(_ context.Context, _ string) (view.Order, error) {
	return view.Order{}, nil
}

func (f *fakeCheckoutPort) PickupPoints(_ context.Context, _ string) ([]viewcheckout.PickupPoint, error) {
	return f.pickups, nil
}

func (f *fakeCheckoutPort) SellerFinance(_ context.Context, _, _ string, _ int) (viewcheckout.FinanceReport, error) {
	return f.finances, nil
}

func (f *fakeCheckoutPort) SellerStats(_ context.Context, _ string) (viewcheckout.SellerStats, error) {
	return f.stats, nil
}

func (f *fakeCheckoutPort) ListSellerOrders(_ context.Context, _, _ string, _ int) ([]viewcheckout.SellerOrder, string, error) {
	return f.orders, "", nil
}

func (f *fakeCheckoutPort) SetLineShipping(_ context.Context, _, _, _, _ string) (viewcheckout.ShippingLine, error) {
	return f.shipping, nil
}

func (f *fakeCheckoutPort) GetOrder(_ context.Context, _ string) (view.Order, error) {
	return f.order, f.err
}

type fakeCartPort struct {
	cart view.Cart
	err  error
}

func (f *fakeCartPort) AddItem(_ context.Context, _, _, _ string, _ int32) (view.Cart, error) {
	return f.cart, f.err
}

func (f *fakeCartPort) Get(_ context.Context, _, _ string) (view.Cart, error) {
	return f.cart, f.err
}

func (f *fakeCartPort) RemoveItem(_ context.Context, _, _, _ string) (view.Cart, error) {
	return f.cart, f.err
}

func (f *fakeCartPort) SetQuantity(_ context.Context, _, _, _ string, _ int32) (view.Cart, error) {
	return view.Cart{}, nil
}

func (f *fakeCartPort) Clear(_ context.Context, _, _ string) error { return f.err }

func (f *fakeCartPort) Merge(_ context.Context, _, _ string) (view.Cart, error) {
	return f.cart, f.err
}

func newTestRouter(t *testing.T, port viewcatalog.CatalogPort, checkout viewcheckout.CheckoutPort) http.Handler {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	NewRouter(Config{RequestTimeout: time.Second, MaxConcurrent: 10, CORSOrigins: []string{"http://localhost:3000"}},
		viewcatalog.NewService(port, log),
		viewcheckout.NewService(checkout),
		viewcart.NewService(&fakeCartPort{cart: view.Cart{Items: []view.CartItem{{SKU: "HM-A", Quantity: 2}}}}),
		nil, nil, nil, nil, AssistantConfig{}, log)(r)
	return r
}

// fakeTokens issues role-tagged bearer tokens for the seller guard tests.
type fakeTokens struct{}

func (fakeTokens) Parse(token string) (viewauth.Identity, error) {
	switch token {
	case "seller-token":
		return viewauth.Identity{UserID: "u-seller", Role: "seller"}, nil
	case "buyer-token":
		return viewauth.Identity{UserID: "u-buyer", Role: "buyer"}, nil
	case "admin-token":
		return viewauth.Identity{UserID: "u-admin", Role: "admin"}, nil
	default:
		return viewauth.Identity{}, viewauth.ErrUnauthenticated
	}
}

func newSellerRouter(t *testing.T, port viewcatalog.CatalogPort, checkout viewcheckout.CheckoutPort) http.Handler {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	NewRouter(Config{RequestTimeout: time.Second, MaxConcurrent: 10, CORSOrigins: []string{"http://localhost:3000"}},
		viewcatalog.NewService(port, log),
		viewcheckout.NewService(checkout),
		viewcart.NewService(&fakeCartPort{}),
		viewauth.NewService(fakeTokens{}, nil),
		nil, nil, viewreviews.NewService(nil),
		AssistantConfig{}, log)(r)
	return r
}

// The q/category_id switch (stage E4) must route a faceted query to Search
// and plain browsing to the keyset List — checked both ways via call counters.
func TestQuerySwitchRoutesBetweenSearchAndList(t *testing.T) {
	t.Parallel()

	port := &fakePort{page: viewcatalog.Page{Items: []view.Product{sampleProduct()}}}
	srv := httptest.NewServer(newTestRouter(t, port, &fakeCheckoutPort{order: sampleOrder()}))
	defer srv.Close()

	// A RU text query hits the hybrid search: the response carries total.
	resp, err := http.Get(srv.URL + "/api/v1/products?q=%D0%BA%D0%BE%D0%B2%D1%80%D0%B8%D0%BA&limit=10")
	if err != nil {
		t.Fatalf("GET search: %v", err)
	}
	defer resp.Body.Close()
	var searchOut searchResponse
	if err := json.NewDecoder(resp.Body).Decode(&searchOut); err != nil {
		t.Fatalf("decode search: %v", err)
	}
	if searchOut.Total != 1 || len(searchOut.Items) != 1 || searchOut.Degraded {
		t.Fatalf("unexpected search body: %+v", searchOut)
	}
	if port.searchCalls != 1 || port.listCalls != 0 {
		t.Fatalf("search routing: searchCalls=%d listCalls=%d", port.searchCalls, port.listCalls)
	}

	// category_id switches too.
	resp2, err := http.Get(srv.URL + "/api/v1/products?category_id=cat-1")
	if err != nil {
		t.Fatalf("GET category: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("category status %d", resp2.StatusCode)
	}
	if port.searchCalls != 2 {
		t.Fatalf("category must route to search, searchCalls=%d", port.searchCalls)
	}

	// No query params: plain browsing, Search untouched.
	resp3, err := http.Get(srv.URL + "/api/v1/products")
	if err != nil {
		t.Fatalf("GET list: %v", err)
	}
	defer resp3.Body.Close()
	var listOut listResponse
	if err := json.NewDecoder(resp3.Body).Decode(&listOut); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listOut.Items) != 1 {
		t.Fatalf("unexpected list body: %+v", listOut)
	}
	if port.listCalls != 1 || port.searchCalls != 2 {
		t.Fatalf("list routing: searchCalls=%d listCalls=%d", port.searchCalls, port.listCalls)
	}
}

func TestListReturnsItems(t *testing.T) {
	t.Parallel()

	port := &fakePort{page: viewcatalog.Page{Items: []view.Product{sampleProduct()}}}
	srv := httptest.NewServer(newTestRouter(t, port, &fakeCheckoutPort{order: sampleOrder()}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/products")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var out listResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Items) != 1 || out.Items[0].Title != "Тестовый товар" || out.Degraded {
		t.Fatalf("unexpected body: %+v", out)
	}
}

func TestListDegradesWith200AndFlag(t *testing.T) {
	t.Parallel()

	port := &fakePort{err: context.DeadlineExceeded}
	srv := httptest.NewServer(newTestRouter(t, port, &fakeCheckoutPort{order: sampleOrder()}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/products")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("degraded response must still be 200, got %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Degraded") != "true" {
		t.Fatal("X-Degraded header missing")
	}
	var out listResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !out.Degraded || len(out.Items) != 0 {
		t.Fatalf("unexpected degraded body: %+v", out)
	}
}

func TestGetNotFound(t *testing.T) {
	t.Parallel()

	port := &fakePort{err: view.ErrNotFound}
	srv := httptest.NewServer(newTestRouter(t, port, &fakeCheckoutPort{order: sampleOrder()}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/products/abc")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status %d, want 404", resp.StatusCode)
	}
}

func sampleProduct() view.Product {
	return view.Product{
		ID:       "11111111-1111-1111-1111-111111111111",
		SKU:      "HM-TEST-001",
		Title:    "Тестовый товар",
		Category: "Тесты",
		Price:    view.Money{MinorUnits: 9900, Currency: "RUB"},
	}
}

func sampleOrder() view.Order {
	return view.Order{
		ID:     "55555555-5555-5555-5555-555555555555",
		Status: "PAID",
		Items: []view.OrderItem{{
			SKU:       "HM-TEST-001",
			Title:     "Тестовый товар",
			Quantity:  1,
			UnitPrice: view.Money{MinorUnits: 9900, Currency: "RUB"},
		}},
		Total:       view.Money{MinorUnits: 9900, Currency: "RUB"},
		PaymentTxID: "tx_1",
	}
}

func TestCreateOrderHappyPath(t *testing.T) {
	t.Parallel()

	port := &fakePort{}
	srv := httptest.NewServer(newTestRouter(t, port, &fakeCheckoutPort{order: sampleOrder()}))
	defer srv.Close()

	body := `{"idempotency_key":"k1","items":[{"sku":"HM-TEST-001","quantity":1}]}`
	resp, err := http.Post(srv.URL+"/api/v1/orders", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status %d, want 201", resp.StatusCode)
	}
	var out orderDTO
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Status != "PAID" || out.Total.MinorUnits != 9900 || len(out.Items) != 1 {
		t.Fatalf("unexpected order: %+v", out)
	}
}

func TestCreateOrderRequiresKey(t *testing.T) {
	t.Parallel()

	port := &fakePort{}
	srv := httptest.NewServer(newTestRouter(t, port, &fakeCheckoutPort{order: sampleOrder()}))
	defer srv.Close()

	body := `{"items":[{"sku":"HM-TEST-001","quantity":1}]}`
	resp, err := http.Post(srv.URL+"/api/v1/orders", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", resp.StatusCode)
	}
}

func TestCreateOrderSurfacesUpstreamFailure(t *testing.T) {
	t.Parallel()

	port := &fakePort{}
	checkout := &fakeCheckoutPort{err: context.DeadlineExceeded}
	srv := httptest.NewServer(newTestRouter(t, port, checkout))
	defer srv.Close()

	body := `{"idempotency_key":"k1","items":[{"sku":"HM-TEST-001","quantity":1}]}`
	resp, err := http.Post(srv.URL+"/api/v1/orders", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	// Writes never degrade into fake success.
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status %d, want 502", resp.StatusCode)
	}
}

func (p *fakePort) TrackBannerClick(_ context.Context, _ string) (int64, error) {
	return 0, nil
}

func (p *fakePort) ListActiveBanners(_ context.Context, _ int) ([]view.Banner, error) {
	return p.banners, nil
}

func (p *fakePort) ListMerchantBanners(_ context.Context, _ string) ([]view.Banner, error) {
	return nil, nil
}

func (p *fakePort) CreateBanner(_ context.Context, b view.Banner) (view.Banner, error) {
	return b, nil
}

func (p *fakePort) Boost(_ context.Context, _, _ string, _ int) (view.Product, error) {
	return view.Product{}, nil
}

func (p *fakePort) Similar(ctx context.Context, id string, limit int) ([]view.Product, error) {
	return nil, nil
}

func (p *fakePort) GetBySkus(_ context.Context, skus []string) ([]view.Product, error) {
	out := make([]view.Product, 0, len(skus))
	for _, p := range p.page.Items {
		for _, sku := range skus {
			if p.SKU == sku {
				out = append(out, p)
			}
		}
	}
	return out, nil
}
func (p *fakePort) CreateProduct(ctx context.Context, prod view.Product) (view.Product, error) {
	return prod, nil
}

func (p *fakePort) UpdateProduct(ctx context.Context, prod view.Product) (view.Product, error) {
	return prod, nil
}

func (p *fakePort) ListByMerchant(ctx context.Context, merchantID, cursor string, limit int) (viewcatalog.Page, error) {
	return viewcatalog.Page{}, nil
}

func (p *fakePort) GetMerchantByUser(ctx context.Context, userID string) (view.Merchant, error) {
	return view.Merchant{ID: "m-1", Slug: "hypermarket", Title: "Hypermarket"}, nil
}
