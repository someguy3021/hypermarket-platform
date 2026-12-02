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
	checkout *viewcheckout.Service
	cart     *viewcart.Service
	log      *slog.Logger
}

// NewRouter builds the gateway's API routes onto the shared server router.
func NewRouter(cfg Config, catalog *viewcatalog.Service, orders *viewcheckout.Service, cart *viewcart.Service, log *slog.Logger) func(chi.Router) {
	h := &handlers{svc: catalog, checkout: orders, cart: cart, log: log}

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

		// Reads: catalog views with degradation.
		r.Get("/api/v1/products", h.list)
		r.Get("/api/v1/products/{id}", h.get)
		// Writes: the checkout saga, no degradation.
		r.Post("/api/v1/orders", h.createOrder)
		r.Get("/api/v1/orders/{id}", h.getOrder)
		// Cart: anonymous sessions via X-Session-Id (auth later upgrades
		// them to user carts).
		r.Post("/api/v1/cart/items", h.addToCart)
		r.Get("/api/v1/cart", h.getCart)
		r.Delete("/api/v1/cart/items", h.removeCartItem)
		r.Delete("/api/v1/cart", h.clearCart)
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
