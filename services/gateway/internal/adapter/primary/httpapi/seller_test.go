package httpapi

// Seller cabinet API tests (S2–S7): the role guard, the finance report
// JSON/CSV surfaces, banners and the boost endpoint over the real router.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
)

func sellerTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	port := &fakePort{page: viewcatalog.Page{Items: []view.Product{sampleProduct()}}}
	co := &fakeCheckoutPort{
		stats: viewcheckout.SellerStats{PaidOrders: 2, RevenueMinor: 5667000, Currency: "RUB"},
		orders: []viewcheckout.SellerOrder{{
			ID: "21f98222-3e33-4c9f-a2fe-7c36d4ba5d85", Status: "paid",
			RevenueMinor: 5667000, Currency: "RUB", CreatedAt: "2026-12-18T06:43:44Z",
			Lines: []viewcheckout.SellerOrderLine{{SKU: "HM-CPU-001", Title: "Процессор", Quantity: 2, RevenueMinor: 5598000}},
		}},
		finances: viewcheckout.FinanceReport{
			Lines: []viewcheckout.FinanceLine{{
				OrderID: "21f98222", CreatedAt: "2026-12-18T06:43:44Z",
				SKU: "HM-CPU-001", Title: "Процессор, 2 шт", Quantity: 2,
				RevenueMinor: 5598000, CommissionPercent: 15,
				FeeMinor: 839700, PayoutMinor: 4758300, OrderStatus: "paid",
			}},
			Totals: viewcheckout.FinanceTotals{RevenueMinor: 5667000, FeesMinor: 850050, PayoutMinor: 4816950, PaidLines: 2, Currency: "RUB"},
		},
		shipping: viewcheckout.ShippingLine{SKU: "HM-CPU-001", Status: "collected"},
	}
	return httptest.NewServer(newSellerRouter(t, port, co))
}

func doJSON(t *testing.T, srv *httptest.Server, method, path, token, body string) (*http.Response, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	out := map[string]any{}
	if resp.StatusCode != http.StatusNoContent {
		_ = json.NewDecoder(resp.Body).Decode(&out)
	}
	return resp, out
}

func TestSellerRoutesRequireAuth(t *testing.T) {
	t.Parallel()

	srv := sellerTestServer(t)
	defer srv.Close()

	for _, path := range []string{
		"/api/v1/seller/merchant",
		"/api/v1/seller/stats",
		"/api/v1/seller/orders",
		"/api/v1/seller/finance",
		"/api/v1/seller/finance.csv",
		"/api/v1/seller/banners",
		"/api/v1/seller/questions",
	} {
		resp, _ := doJSON(t, srv, http.MethodGet, path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s without token: want 401, got %d", path, resp.StatusCode)
		}
		// A garbage token is the same 401.
		resp2, _ := doJSON(t, srv, http.MethodGet, path, "garbage", "")
		resp2.Body.Close()
		if resp2.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s with garbage token: want 401, got %d", path, resp2.StatusCode)
		}
	}
}

func TestSellerRoutesRejectNonSellerRole(t *testing.T) {
	t.Parallel()

	srv := sellerTestServer(t)
	defer srv.Close()

	resp, _ := doJSON(t, srv, http.MethodGet, "/api/v1/seller/merchant", "buyer-token", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("buyer on seller route: want 403, got %d", resp.StatusCode)
	}
}

func TestSellerMerchantIdentityAndStats(t *testing.T) {
	t.Parallel()

	srv := sellerTestServer(t)
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodGet, "/api/v1/seller/merchant", "seller-token", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("merchant: status %d (%v)", resp.StatusCode, body)
	}
	if body["id"] != "m-1" || body["slug"] != "hypermarket" {
		t.Fatalf("merchant drifted: %v", body)
	}

	resp2, body2 := doJSON(t, srv, http.MethodGet, "/api/v1/seller/stats", "seller-token", "")
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK || body2["paid_orders"] == nil {
		t.Fatalf("stats: status %d body %v", resp2.StatusCode, body2)
	}
}

func TestSellerOrdersListShapes(t *testing.T) {
	t.Parallel()

	srv := sellerTestServer(t)
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodGet, "/api/v1/seller/orders?limit=5", "seller-token", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("orders: status %d", resp.StatusCode)
	}
	orders, ok := body["orders"].([]any)
	if !ok || len(orders) != 1 {
		t.Fatalf("orders drifted: %v", body)
	}
	first, _ := orders[0].(map[string]any)
	if first["id"] != "21f98222-3e33-4c9f-a2fe-7c36d4ba5d85" || first["status"] != "paid" {
		t.Fatalf("order fields drifted: %v", first)
	}
}

func TestSellerSetLineShipping(t *testing.T) {
	t.Parallel()

	srv := sellerTestServer(t)
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodPost,
		"/api/v1/seller/orders/21f98222/lines/HM-CPU-001/shipping",
		"seller-token", `{"status":"collected"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || body["sku"] != "HM-CPU-001" || body["status"] != "collected" {
		t.Fatalf("shipping: status %d body %v", resp.StatusCode, body)
	}

	// A missing status is a client error.
	resp2, _ := doJSON(t, srv, http.MethodPost,
		"/api/v1/seller/orders/21f98222/lines/HM-CPU-001/shipping",
		"seller-token", `{}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing status: want 400, got %d", resp2.StatusCode)
	}
}

func TestSellerFinanceJSONShape(t *testing.T) {
	t.Parallel()

	srv := sellerTestServer(t)
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodGet, "/api/v1/seller/finance?limit=10", "seller-token", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("finance: status %d", resp.StatusCode)
	}
	lines, ok := body["lines"].([]any)
	if !ok || len(lines) != 1 {
		t.Fatalf("lines drifted: %v", body)
	}
	line, _ := lines[0].(map[string]any)
	if line["commission_percent"] != float64(15) || line["platform_fee_minor"] != float64(839700) {
		t.Fatalf("commission snapshot drifted: %v", line)
	}
	totals, _ := body["totals"].(map[string]any)
	if totals == nil || totals["payout_minor"] != float64(4816950) {
		t.Fatalf("totals drifted: %v", totals)
	}
}

func TestSellerFinanceCSVDownload(t *testing.T) {
	t.Parallel()

	srv := sellerTestServer(t)
	defer srv.Close()

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/seller/finance.csv", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer seller-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET csv: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("csv status %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content-type %q", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "finance-report.csv") {
		t.Fatalf("content-disposition %q", cd)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	// UTF-8 BOM first, quoted comma-title, the totals row last.
	if !strings.HasPrefix(string(raw), "\xEF\xBB\xBF") {
		t.Fatal("csv must start with the UTF-8 BOM")
	}
	if !strings.Contains(string(raw), `"Процессор, 2 шт"`) {
		t.Fatalf("comma title not quoted:\n%s", raw)
	}
	if !strings.Contains(string(raw), "ИТОГО,") {
		t.Fatalf("totals row missing:\n%s", raw)
	}
}

func TestSellerBannersRoundTrip(t *testing.T) {
	t.Parallel()

	srv := sellerTestServer(t)
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodPost, "/api/v1/seller/banners",
		"seller-token", `{"title":"Коврики AquaStep","subtitle":"Хиты сезона","cta_href":"/search?q=коврики"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create banner: status %d body %v", resp.StatusCode, body)
	}
	if body["title"] != "Коврики AquaStep" {
		t.Fatalf("banner drifted: %v", body)
	}

	// Missing title is a client error.
	resp2, _ := doJSON(t, srv, http.MethodPost, "/api/v1/seller/banners", "seller-token", `{}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty title: want 400, got %d", resp2.StatusCode)
	}

	resp3, body3 := doJSON(t, srv, http.MethodGet, "/api/v1/seller/banners", "seller-token", "")
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("list banners: status %d", resp3.StatusCode)
	}
	if _, ok := body3["banners"].([]any); !ok {
		t.Fatalf("banners must be a non-nil array, got: %v", body3)
	}
}

func TestSellerBoostProduct(t *testing.T) {
	t.Parallel()

	srv := sellerTestServer(t)
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodPost, "/api/v1/seller/products/p-1/boost",
		"seller-token", `{"days":7}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || body["sku"] == nil {
		t.Fatalf("boost: status %d body %v", resp.StatusCode, body)
	}
}
