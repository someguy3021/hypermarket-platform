package httpapi

// T1 handler tests: the auth surface, the admin surface (role guard +
// campaigns/stock/notifications/orders), the assistant config/chat
// degrade paths, and the campaign-promo decoration.

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	adminv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/admin/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewassistant"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewauth"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcart"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewreviews"
)

// fakeAssistantPort records the turn input and streams a fixed event set.
type fakeAssistantPort struct {
	got viewassistant.ChatInput
}

func (f *fakeAssistantPort) Chat(_ context.Context, in viewassistant.ChatInput, emit viewassistant.Emitter) error {
	f.got = in
	emit(viewassistant.Event{Kind: viewassistant.EventTierNotice, TierResolved: "fast"})
	emit(viewassistant.Event{Kind: viewassistant.EventTextDelta, Text: "Возьмите Astral R7"})
	emit(viewassistant.Event{Kind: viewassistant.EventDone})
	return nil
}

func authAdminServer(t *testing.T, auth *fakeAuthPort, admin *fakeAdminPort) *httptest.Server {
	t.Helper()
	return httptest.NewServer(newFullRouter(t,
		&fakePort{page: viewcatalog.Page{Items: []view.Product{sampleProduct()}}},
		&fakeCheckoutPort{}, &fakeCartPort{}, &fakeReviewsPort{}, auth, admin))
}

func TestAuthRegisterLoginRefresh(t *testing.T) {
	auth := &fakeAuthPort{
		userID: "u-1",
		pair:   viewauth.TokenPair{UserID: "u-1", Role: "buyer", AccessToken: "at-1", RefreshToken: "rt-1"},
	}
	srv := authAdminServer(t, auth, &fakeAdminPort{})
	defer srv.Close()

	// Register.
	resp, body := doJSON(t, srv, http.MethodPost, "/api/v1/auth/register", "",
		`{"username":"anna","password":"password123"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || body["user_id"] != "u-1" {
		t.Fatalf("register: status %d body %v", resp.StatusCode, body)
	}

	// Register without credentials → 400 (the usecase validates).
	resp2, _ := doJSON(t, srv, http.MethodPost, "/api/v1/auth/register", "", `{}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty register: want 400, got %d", resp2.StatusCode)
	}

	// Login: the snake_case storefront contract.
	resp3, body3 := doJSON(t, srv, http.MethodPost, "/api/v1/auth/login", "",
		`{"username":"anna","password":"password123"}`)
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("login: status %d", resp3.StatusCode)
	}
	for _, key := range []string{"user_id", "role", "access_token", "refresh_token"} {
		if body3[key] == nil {
			t.Fatalf("login contract missing %q: %v", key, body3)
		}
	}

	// Bad credentials → 401.
	auth.err = viewauth.ErrUnauthenticated
	resp4, _ := doJSON(t, srv, http.MethodPost, "/api/v1/auth/login", "",
		`{"username":"anna","password":"wrong"}`)
	resp4.Body.Close()
	if resp4.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad login: want 401, got %d", resp4.StatusCode)
	}
	auth.err = nil

	// Refresh.
	resp5, body5 := doJSON(t, srv, http.MethodPost, "/api/v1/auth/refresh", "",
		`{"refresh_token":"rt-1"}`)
	defer resp5.Body.Close()
	if resp5.StatusCode != http.StatusOK || body5["access_token"] != "at-1" {
		t.Fatalf("refresh: status %d body %v", resp5.StatusCode, body5)
	}
}

func TestAdminRoleGuard(t *testing.T) {
	srv := authAdminServer(t, &fakeAuthPort{}, &fakeAdminPort{})
	defer srv.Close()

	paths := []string{
		"/api/v1/admin/orders",
		"/api/v1/admin/stock",
		"/api/v1/admin/notifications",
		"/api/v1/admin/campaigns",
	}

	// Anonymous → 401 (no identity at all). stock is POST-only.
	for _, p := range paths {
		method := http.MethodGet
		if p == "/api/v1/admin/stock" {
			method = http.MethodPost
		}
		resp, _ := doJSON(t, srv, method, p, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s anonymous: want 401, got %d", p, resp.StatusCode)
		}
	}

	// A buyer role → 403 (requireAdmin).
	for _, p := range paths {
		method := http.MethodGet
		if p == "/api/v1/admin/stock" {
			method = http.MethodPost
		}
		resp, _ := doJSON(t, srv, method, p, "buyer-token", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s buyer: want 403, got %d", p, resp.StatusCode)
		}
	}

	// An admin role passes.
	for _, p := range paths {
		resp, _ := doJSON(t, srv, http.MethodGet, p, "admin-token", "")
		resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			t.Fatalf("%s admin: unexpected %d", p, resp.StatusCode)
		}
	}
}

func TestAdminCampaignsLifecycle(t *testing.T) {
	admin := &fakeAdminPort{campaigns: []*adminv1.Campaign{{
		Id: "camp-1", Name: "Скидки на процессоры", DiscountPercent: 15, Active: true,
	}}}
	srv := authAdminServer(t, &fakeAuthPort{}, admin)
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodGet, "/api/v1/admin/campaigns", "admin-token", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: status %d", resp.StatusCode)
	}
	campaigns, _ := body["campaigns"].([]any)
	if len(campaigns) != 1 {
		t.Fatalf("campaigns drifted: %v", body)
	}

	resp2, body2 := doJSON(t, srv, http.MethodPost, "/api/v1/admin/campaigns", "admin-token",
		`{"name":"Новая акция","discount_percent":20,"skus":["HM-CPU-001"]}`)
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK && resp2.StatusCode != http.StatusCreated {
		t.Fatalf("create: status %d body %v", resp2.StatusCode, body2)
	}

	// Toggle active.
	resp3, _ := doJSON(t, srv, http.MethodPost, "/api/v1/admin/campaigns/camp-1/active", "admin-token",
		`{"active":false}`)
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("set-active: status %d", resp3.StatusCode)
	}

	// Delete.
	delReq, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/admin/campaigns/camp-1", nil)
	delReq.Header.Set("Authorization", "Bearer admin-token")
	resp4, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	resp4.Body.Close()
	if resp4.StatusCode != http.StatusOK {
		t.Fatalf("delete: status %d", resp4.StatusCode)
	}
}

func TestAdminOrdersStockNotifications(t *testing.T) {
	admin := &fakeAdminPort{
		orders:        &adminv1.ListOrdersResponse{},
		notifications: &adminv1.ListNotificationsResponse{},
	}
	srv := authAdminServer(t, &fakeAuthPort{}, admin)
	defer srv.Close()

	resp, _ := doJSON(t, srv, http.MethodGet, "/api/v1/admin/orders?limit=10", "admin-token", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin orders: status %d", resp.StatusCode)
	}

	resp2, _ := doJSON(t, srv, http.MethodPost, "/api/v1/admin/stock", "admin-token",
		`{"sku":"HM-CPU-001","available":42}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("stock: status %d", resp2.StatusCode)
	}

	resp3, _ := doJSON(t, srv, http.MethodGet, "/api/v1/admin/notifications", "admin-token", "")
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("notifications: status %d", resp3.StatusCode)
	}
}

func TestAssistantConfigAndChatValidation(t *testing.T) {
	// The fixture wires a nil assistant: the chat/config routes are
	// disabled at the router level (the honest degrade contract) — the
	// storefront hides the widget when the config 404s/405s.
	srv := authAdminServer(t, &fakeAuthPort{}, &fakeAdminPort{})
	defer srv.Close()

	if _, err := http.Get(srv.URL + "/api/v1/assistant/config"); err != nil {
		t.Fatalf("config probe: %v", err)
	} // route absent → any status but the assertion below is about chat
	resp2, _ := doJSON(t, srv, http.MethodPost, "/api/v1/assistant/chat", "", `{}`)
	resp2.Body.Close()
	if resp2.StatusCode >= http.StatusInternalServerError {
		t.Fatalf("disabled assistant must not 5xx: %d", resp2.StatusCode)
	}
}

func TestAssistantChatStreamsEvents(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	assistantPort := &fakeAssistantPort{}
	NewRouter(Config{RequestTimeout: time.Second, MaxConcurrent: 10, CORSOrigins: []string{"http://localhost:3000"}},
		viewcatalog.NewService(&fakePort{}, log),
		viewcheckout.NewService(&fakeCheckoutPort{}),
		viewcart.NewService(&fakeCartPort{}),
		nil, nil,
		viewassistant.NewService(assistantPort, log),
		viewreviews.NewService(&fakeReviewsPort{}),
		AssistantConfig{}, log)(r)
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/v1/assistant/chat", "application/json",
		strings.NewReader(`{"session_id":"s-1","message":"Подскажи процессор","tier":"fast"}`))
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chat status %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	raw, _ := io.ReadAll(resp.Body)
	// The stub streams tier → delta → done; each event is SSE-framed.
	for _, kind := range []string{"event: tier", "event: delta", "event: done"} {
		if !strings.Contains(string(raw), kind) {
			t.Fatalf("stream missing %q: %s", kind, raw)
		}
	}
	// The turn input carried the session/message/tier.
	if assistantPort.got.SessionID != "s-1" || assistantPort.got.Message != "Подскажи процессор" || assistantPort.got.Tier != "fast" {
		t.Fatalf("chat input drifted: %+v", assistantPort.got)
	}
}
