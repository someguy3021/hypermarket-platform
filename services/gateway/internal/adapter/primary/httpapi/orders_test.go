package httpapi

// T1 handler tests: orders surface, public banners, categories and the
// cart mutations — through the full router (all services wired).

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	adminv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/admin/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
)

func TestCreateOrderHappyAndValidation(t *testing.T) {
	co := &fakeCheckoutPort{order: sampleOrder()}
	srv := httptest.NewServer(newFullRouter(t,
		&fakePort{}, co, &fakeCartPort{}, &fakeReviewsPort{}, &fakeAuthPort{}, &fakeAdminPort{}))
	defer srv.Close()

	// Happy path: the mapped view carries the saga result.
	resp, body := doJSON(t, srv, http.MethodPost, "/api/v1/orders", "buyer-token",
		`{"idempotency_key":"k-1","items":[{"sku":"HM-A","quantity":2}],"delivery_method":"courier","address":"Ленина 1","promo_code":"OZON10"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create: status %d body %v", resp.StatusCode, body)
	}
	if body["id"] == nil {
		t.Fatalf("order body drifted: %v", body)
	}

	// A missing idempotency key is a client error.
	resp2, _ := doJSON(t, srv, http.MethodPost, "/api/v1/orders", "", `{"items":[]}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing key: want 400, got %d", resp2.StatusCode)
	}

	// Broken JSON is a client error.
	resp3, _ := doJSON(t, srv, http.MethodPost, "/api/v1/orders", "", "{not json")
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad json: want 400, got %d", resp3.StatusCode)
	}
}

func TestGetOrderMapsAndMissing(t *testing.T) {
	co := &fakeCheckoutPort{order: sampleOrder()}
	srv := httptest.NewServer(newFullRouter(t, &fakePort{}, co, &fakeCartPort{}, &fakeReviewsPort{}, &fakeAuthPort{}, &fakeAdminPort{}))
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodGet, "/api/v1/orders/o-1", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get: status %d body %v", resp.StatusCode, body)
	}
	items, _ := body["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items drifted: %v", body)
	}

	// Unknown order → ErrOrderNotFound → 404 through the handler mapping.
	co2 := &fakeCheckoutPort{order: sampleOrder(), err: view.ErrOrderNotFound}
	srv2 := httptest.NewServer(newFullRouter(t, &fakePort{}, co2, &fakeCartPort{}, &fakeReviewsPort{}, &fakeAuthPort{}, &fakeAdminPort{}))
	defer srv2.Close()
	resp2, _ := doJSON(t, srv2, http.MethodGet, "/api/v1/orders/missing", "", "")
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown order: want 404, got %d", resp2.StatusCode)
	}
}

func TestPickupPointsAndOrderedWith(t *testing.T) {
	co := &fakeCheckoutPort{}
	co.pickups = []viewcheckout.PickupPoint{{ID: "pvz-1", Title: "ПВЗ Центр", City: "Москва", Address: "Тверская 1"}}
	co.coSkus = []string{"HM-MB-001"}
	srv := httptest.NewServer(newFullRouter(t, &fakePort{}, co, &fakeCartPort{}, &fakeReviewsPort{}, &fakeAuthPort{}, &fakeAdminPort{}))
	defer srv.Close()

	resp, points := doJSONArray(t, srv, http.MethodGet, "/api/v1/pickup-points?city=Москва")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pickups: status %d", resp.StatusCode)
	}
	if len(points) != 1 {
		t.Fatalf("pickups drifted: %v", points)
	}

	resp2, coItems := doJSONArray(t, srv, http.MethodGet, "/api/v1/products/HM-A/ordered-with")
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("ordered-with: status %d", resp2.StatusCode)
	}
	// The handler enriches SKUs through GetBySkus (nil in this fake) —
	// the endpoint still answers a valid empty array.
	if coItems == nil {
		t.Fatal("ordered-with must answer an array")
	}
}

func TestCategoriesEndpoint(t *testing.T) {
	srv := fullTestServer(t)
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodGet, "/api/v1/categories", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("categories: status %d", resp.StatusCode)
	}
	cats, _ := body["categories"].([]any)
	if len(cats) != 1 {
		t.Fatalf("categories drifted: %v", body)
	}
}

func TestPublicBannersSurface(t *testing.T) {
	port := &fakePort{}
	port.banners = []view.Banner{{ID: "b-1", Title: "Гипермаркет технологий", CTAHref: "/sale", Active: true}}
	srv := httptest.NewServer(newFullRouter(t, port, &fakeCheckoutPort{}, &fakeCartPort{}, &fakeReviewsPort{}, &fakeAuthPort{}, &fakeAdminPort{}))
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodGet, "/api/v1/banners?limit=5", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("banners: status %d", resp.StatusCode)
	}
	banners, _ := body["banners"].([]any)
	if len(banners) != 1 {
		t.Fatalf("banners drifted: %v", body)
	}

	// Click tracking returns the fresh counter.
	resp2, body2 := doJSON(t, srv, http.MethodPost, "/api/v1/banners/b-1/click", "", "")
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK || body2["clicks"] == nil {
		t.Fatalf("click: status %d body %v", resp2.StatusCode, body2)
	}
}

func TestCartMutationsFlow(t *testing.T) {
	cart := &fakeCartPort{cart: view.Cart{Items: []view.CartItem{{SKU: "HM-A", Quantity: 2}}}}
	srv := httptest.NewServer(newFullRouter(t, &fakePort{}, &fakeCheckoutPort{}, cart, &fakeReviewsPort{}, &fakeAuthPort{}, &fakeAdminPort{}))
	defer srv.Close()

	// Add without a session header → 400.
	resp, _ := doJSON(t, srv, http.MethodPost, "/api/v1/cart/items", "", `{"sku":"HM-A","quantity":1}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("no session: want 400, got %d", resp.StatusCode)
	}

	// With the header: add, patch quantity, remove, clear.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/cart/items", nil)
	req.Header.Set("X-Session-Id", "sess-e2e")
	req.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(mustJSON(req, `{"sku":"HM-A","quantity":2}`))
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("add: status %d", resp2.StatusCode)
	}

	patchReq, _ := http.NewRequest(http.MethodPatch, srv.URL+"/api/v1/cart/items", nil)
	patchReq.Header.Set("X-Session-Id", "sess-e2e")
	patchReq.Header.Set("Content-Type", "application/json")
	resp3, err := http.DefaultClient.Do(mustJSON(patchReq, `{"sku":"HM-A","quantity":5}`))
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("patch: status %d", resp3.StatusCode)
	}

	delReq, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/cart/items", nil)
	delReq.Header.Set("X-Session-Id", "sess-e2e")
	delReq.Header.Set("Content-Type", "application/json")
	resp4, err := http.DefaultClient.Do(mustJSON(delReq, `{"sku":"HM-A"}`))
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	resp4.Body.Close()
	if resp4.StatusCode != http.StatusOK {
		t.Fatalf("remove: status %d", resp4.StatusCode)
	}

	clearReq, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/cart", nil)
	clearReq.Header.Set("X-Session-Id", "sess-e2e")
	resp5, err := http.DefaultClient.Do(clearReq)
	if err != nil {
		t.Fatalf("clear: %v", err)
	}
	resp5.Body.Close()
	if resp5.StatusCode != http.StatusOK {
		t.Fatalf("clear: status %d", resp5.StatusCode)
	}
}

func TestPromosDecorationOnList(t *testing.T) {
	port := &fakePort{page: viewcatalog.Page{Items: []view.Product{sampleProduct()}}}
	admin := &fakeAdminPort{promotions: []*adminv1.Promotion{{
		Sku: sampleProduct().SKU, DiscountPercent: 15, CampaignId: "camp-1",
	}}}
	srv := httptest.NewServer(newFullRouter(t, port, &fakeCheckoutPort{}, &fakeCartPort{}, &fakeReviewsPort{}, &fakeAuthPort{}, admin))
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodGet, "/api/v1/products?limit=5", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: status %d", resp.StatusCode)
	}
	items, _ := body["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items drifted: %v", body)
	}
	item, _ := items[0].(map[string]any)
	if item["discount_percent"] != float64(15) {
		t.Fatalf("campaign discount not attached: %v", item)
	}
}

func mustJSON(req *http.Request, body string) *http.Request {
	req.Body = io.NopCloser(strings.NewReader(body))
	return req
}

// doJSONArray does a GET and decodes a bare JSON array body.
func doJSONArray(t *testing.T, srv *httptest.Server, method, path string) (*http.Response, []any) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, nil)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	var arr []any
	_ = json.NewDecoder(resp.Body).Decode(&arr)
	return resp, arr
}
