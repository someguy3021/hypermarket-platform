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

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
)

// Config holds edge limits (filled from service configuration).
type Config struct {
	RequestTimeout time.Duration
	MaxConcurrent  int
}

type handlers struct {
	svc      *viewcatalog.Service
	checkout *viewcheckout.Service
	log      *slog.Logger
}

// NewRouter builds the gateway's API routes onto the shared server router.
func NewRouter(cfg Config, catalog *viewcatalog.Service, orders *viewcheckout.Service, log *slog.Logger) func(chi.Router) {
	h := &handlers{svc: catalog, checkout: orders, log: log}

	return func(r chi.Router) {
		r.Use(middleware.Throttle(cfg.MaxConcurrent))
		r.Use(middleware.Timeout(cfg.RequestTimeout))

		// Reads: catalog views with degradation.
		r.Get("/api/v1/products", h.list)
		r.Get("/api/v1/products/{id}", h.get)
		// Writes: the checkout saga, no degradation.
		r.Post("/api/v1/orders", h.createOrder)
		r.Get("/api/v1/orders/{id}", h.getOrder)
	}
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}
