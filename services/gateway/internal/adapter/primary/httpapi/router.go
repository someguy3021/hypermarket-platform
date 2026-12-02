// Package httpapi is the gateway's primary adapter: the REST API the
// storefront consumes. It sits in front of downstream gRPC services and adds
// the edge concerns: rate limiting, per-request timeouts and JSON contracts.
package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/admingrpc"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewauth"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcart"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
)

// Config holds edge limits (filled from service configuration).
type Config struct {
	RequestTimeout time.Duration
	MaxConcurrent  int
	CORSOrigins    []string
}

type handlers struct {
	svc      *viewcatalog.Service
	promos   promosResolver
	checkout *viewcheckout.Service
	cart     *viewcart.Service
	authView *viewauth.Service
	admin    *admingrpc.Client
	log      *slog.Logger
}

// NewRouter builds the gateway's API routes onto the shared server router.
// authView and admin are optional: nil authView disables the identity
// routes; nil admin (or no validator) disables the admin surface.
func NewRouter(cfg Config, catalog *viewcatalog.Service, orders *viewcheckout.Service, cart *viewcart.Service, authView *viewauth.Service, admin *admingrpc.Client, log *slog.Logger) func(chi.Router) {
	h := &handlers{svc: catalog, checkout: orders, cart: cart, authView: authView, admin: admin, promos: promosResolver{admin: admin}, log: log}

	return func(r chi.Router) {
		// The storefront's browser calls hit the gateway cross-origin.
		r.Use(cors.Handler(cors.Options{
			AllowedOrigins:   cfg.CORSOrigins,
			AllowedMethods:   []string{"GET", "POST", "DELETE", "OPTIONS"},
			AllowedHeaders:   []string{"Content-Type", "X-Session-Id", "Authorization"},
			AllowCredentials: false,
		}))
		r.Use(middleware.Throttle(cfg.MaxConcurrent))
		r.Use(middleware.Timeout(cfg.RequestTimeout))

		// Identity (proxied to hm.auth.v1).
		if authView != nil {
			r.Post("/api/v1/auth/register", h.authRegister)
			r.Post("/api/v1/auth/login", h.authLogin)
			r.Post("/api/v1/auth/refresh", h.authRefresh)
		}

		// Reads: catalog views with degradation.
		r.Get("/api/v1/products", h.list)
		r.Get("/api/v1/products/{id}", h.get)
		// Writes: the checkout saga, no degradation.
		r.Post("/api/v1/orders", h.createOrder)
		r.Get("/api/v1/orders/{id}", h.getOrder)
		// Cart: anonymous sessions via X-Session-Id (auth upgrades them to
		// user carts in a later stage).
		r.Post("/api/v1/cart/items", h.addToCart)
		r.Get("/api/v1/cart", h.getCart)
		r.Delete("/api/v1/cart/items", h.removeCartItem)
		r.Delete("/api/v1/cart", h.clearCart)

		// Admin: a valid JWT with the admin role.
		if authView != nil && admin != nil {
			r.Get("/api/v1/admin/orders", h.requireAdmin(h.adminListOrders))
			r.Post("/api/v1/admin/stock", h.requireAdmin(h.adminSetStock))
			r.Get("/api/v1/admin/notifications", h.requireAdmin(h.adminListNotifications))
			r.Get("/api/v1/admin/campaigns", h.requireAdmin(h.adminListCampaigns))
			r.Post("/api/v1/admin/campaigns", h.requireAdmin(h.adminCreateCampaign))
			r.Post("/api/v1/admin/campaigns/{id}/active", h.requireAdmin(h.adminSetCampaignActive))
			r.Delete("/api/v1/admin/campaigns/{id}", h.requireAdmin(h.adminDeleteCampaign))
		}
	}
}

// jsonDecode centralises strict JSON body decoding.
func jsonDecode(r *http.Request, dst any) error {
	return json.NewDecoder(r.Body).Decode(dst)
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}
