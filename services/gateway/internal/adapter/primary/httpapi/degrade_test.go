package httpapi

// T1: degradation paths — when an upstream is down the gateway answers a
// specific 5xx and never fakes success.

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
)

func TestCheckoutDownDegradesWrites(t *testing.T) {
	co := &fakeCheckoutPort{err: errors.New("orders db down")}
	srv := httptest.NewServer(newFullRouter(t, &fakePort{}, co, &fakeCartPort{}, &fakeReviewsPort{}, &fakeAuthPort{}, &fakeAdminPort{}))
	defer srv.Close()

	// A checkout failure on create → 502 (upstream unavailable class).
	resp, _ := doJSON(t, srv, http.MethodPost, "/api/v1/orders", "",
		`{"idempotency_key":"k","items":[{"sku":"HM-A","quantity":1}]}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("create with checkout down: want 502, got %d", resp.StatusCode)
	}
}

func TestCartDownDegradesReads(t *testing.T) {
	cart := &fakeCartPort{err: errors.New("redis down")}
	srv := httptest.NewServer(newFullRouter(t, &fakePort{}, &fakeCheckoutPort{}, cart, &fakeReviewsPort{}, &fakeAuthPort{}, &fakeAdminPort{}))
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/cart", nil)
	req.Header.Set("X-Session-Id", "s-1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("cart read: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("cart read with cart down: want 502, got %d", resp.StatusCode)
	}
}

func TestCatalogDownDegradesList(t *testing.T) {
	port := &fakePort{err: view.ErrNotFound}
	srv := httptest.NewServer(newFullRouter(t, port, &fakeCheckoutPort{}, &fakeCartPort{}, &fakeReviewsPort{}, &fakeAuthPort{}, &fakeAdminPort{}))
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodGet, "/api/v1/products", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list with catalog down: want 200 (degraded), got %d", resp.StatusCode)
	}
	if body["degraded"] != true {
		t.Fatalf("degraded flag missing: %v", body)
	}
}

func TestBySkusEndpoint(t *testing.T) {
	port := &fakePort{page: viewcatalog.Page{Items: []view.Product{sampleProduct()}}}
	srv := httptest.NewServer(newFullRouter(t, port, &fakeCheckoutPort{}, &fakeCartPort{}, &fakeReviewsPort{}, &fakeAuthPort{}, &fakeAdminPort{}))
	defer srv.Close()

	resp, items := doJSONArray(t, srv, http.MethodGet, "/api/v1/products/by-skus?skus=HM-TEST-001")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("by-skus: status %d", resp.StatusCode)
	}
	if len(items) != 1 {
		t.Fatalf("by-skus drifted: %v", items)
	}
}
