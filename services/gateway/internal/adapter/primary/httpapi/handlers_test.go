package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
)

type fakePort struct {
	page viewcatalog.Page
	err  error
}

func (f *fakePort) ListProducts(_ context.Context, _ viewcatalog.Query) (viewcatalog.Page, error) {
	return f.page, f.err
}

func (f *fakePort) GetProduct(_ context.Context, _ string) (view.Product, error) {
	if f.err != nil {
		return view.Product{}, f.err
	}
	return f.page.Items[0], nil
}

func newTestRouter(t *testing.T, port viewcatalog.CatalogPort) http.Handler {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	NewRouter(Config{RequestTimeout: time.Second, MaxConcurrent: 10}, viewcatalog.NewService(port, log), log)(r)
	return r
}

func TestListReturnsItems(t *testing.T) {
	t.Parallel()

	port := &fakePort{page: viewcatalog.Page{Items: []view.Product{sampleProduct()}}}
	srv := httptest.NewServer(newTestRouter(t, port))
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
	srv := httptest.NewServer(newTestRouter(t, port))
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
	srv := httptest.NewServer(newTestRouter(t, port))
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
