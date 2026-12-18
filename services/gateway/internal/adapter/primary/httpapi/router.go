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

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewadmin"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewassistant"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewauth"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcart"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewreviews"
)

// Config holds edge limits (filled from service configuration).
type Config struct {
	RequestTimeout time.Duration
	MaxConcurrent  int
	CORSOrigins    []string
}

// AssistantConfig carries the chat surface limits.
type AssistantConfig struct {
	// TurnTimeout bounds one SSE chat turn.
	TurnTimeout time.Duration
}

type handlers struct {
	svc      *viewcatalog.Service
	promos   promosResolver
	checkout *viewcheckout.Service
	cart     *viewcart.Service
	reviews  *viewreviews.Service
	authView *viewauth.Service
	admin    *viewadmin.Service
	// assistant is optional: nil disables the chat surface (the storefront
	// keeps working — the degradation-first gateway pattern).
	assistantSvc     *viewassistant.Service
	chatLimiter      *sessionLimiter
	chatTurnTimeout  time.Duration
	log              *slog.Logger
}

// NewRouter builds the gateway's API routes onto the shared server router.
// authView and admin are optional: nil authView disables the identity
// routes; nil admin (or no validator) disables the admin surface; nil
// assistant disables the chat surface.
func NewRouter(cfg Config, catalog *viewcatalog.Service, orders *viewcheckout.Service, cart *viewcart.Service, authView *viewauth.Service, admin *viewadmin.Service, assistant *viewassistant.Service, reviews *viewreviews.Service, assistantCfg AssistantConfig, log *slog.Logger) func(chi.Router) {
	h := &handlers{svc: catalog, checkout: orders, cart: cart, reviews: reviews, authView: authView, admin: admin,
		promos: promosResolver{admin: admin}, assistantSvc: assistant,
		chatLimiter: newSessionLimiter(chatWindow, chatRounds),
		chatTurnTimeout: assistantCfg.TurnTimeout, log: log}

	return func(r chi.Router) {
		corsOptions := cors.Options{
			AllowedOrigins:   cfg.CORSOrigins,
			AllowedMethods:   []string{"GET", "POST", "DELETE", "OPTIONS"},
			AllowedHeaders:   []string{"Content-Type", "X-Session-Id", "Authorization"},
			AllowCredentials: false,
		}
		// The storefront's browser calls hit the gateway cross-origin.
		r.Use(cors.Handler(corsOptions))
		r.Use(middleware.Throttle(cfg.MaxConcurrent))
		r.Use(middleware.Timeout(cfg.RequestTimeout))
		// chi answers method-mismatched requests (405) before the middleware
		// chain can intercept a CORS preflight, leaving it header-less — the
		// browser then reports "Failed to fetch" on every POST. An explicit
		// OPTIONS arm (after all Use calls — chi panics otherwise) runs
		// preflights through the same cors middleware.
		preflight := cors.Handler(corsOptions)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		r.Options("/*", http.HandlerFunc(preflight.ServeHTTP))

		// Identity (proxied to hm.auth.v1).
		if authView != nil {
			r.Post("/api/v1/auth/register", h.authRegister)
			r.Post("/api/v1/auth/login", h.authLogin)
			r.Post("/api/v1/auth/refresh", h.authRefresh)
		}

		// Reads: catalog views with degradation.
		r.Get("/api/v1/categories", h.categories)
		r.Get("/api/v1/products", h.list)
		// Phase S7: self-serve banner surface (public carousel feed).
		r.Get("/api/v1/banners", h.activeBanners)
		r.Post("/api/v1/banners/{id}/click", h.trackBannerClick)
		r.Get("/api/v1/products/by-skus", h.bySkus) // static: wins over {id}
		r.Get("/api/v1/products/{id}", h.get)
		r.Get("/api/v1/products/{id}/similar", h.similar)
		r.Get("/api/v1/products/{sku}/ordered-with", h.orderedWith)
		// Phase C: cancel a pending/reserved order (compensation release).
		r.Post("/api/v1/orders/{id}/cancel", h.cancelOrder)
		// Phase D: pickup-point network for the checkout picker.
		r.Get("/api/v1/pickup-points", h.pickupPoints)
		// Seller cabinet API (role=seller guard inside the handlers).
		r.Get("/api/v1/seller/merchant", h.myMerchant)
		r.Get("/api/v1/seller/stats", h.sellerStats)
		r.Get("/api/v1/seller/orders", h.sellerOrders)
		r.Post("/api/v1/seller/orders/{id}/lines/{sku}/shipping", h.setLineShipping)
		// S3: merchant-owned product writes.
		r.Get("/api/v1/seller/products", h.listSellerProducts)
		r.Post("/api/v1/seller/products", h.createSellerProduct)
		r.Patch("/api/v1/seller/products/{id}", h.updateSellerProduct)
		r.Post("/api/v1/seller/products/{id}/boost", h.boostSellerProduct)
		// Phase S7: self-serve banner management.
		r.Post("/api/v1/seller/banners", h.createSellerBanner)
		r.Get("/api/v1/seller/banners", h.listSellerBanners)
		// Reviews: attached to the product's SKU; the card page knows it.
		r.Get("/api/v1/reviews", h.productReviews)
		r.Post("/api/v1/reviews", h.addReview)
		r.Get("/api/v1/rating", h.productRating)
		// Phase E: helpful votes on reviews.
		r.Post("/api/v1/reviews/{id}/vote", h.voteReviewHelpful)
		// Phase S5: buyer Q&A (public card surface + cabinet feed).
		r.Get("/api/v1/products/{sku}/questions", h.listQuestions)
		r.Post("/api/v1/products/{sku}/questions", h.askQuestion)
		r.Get("/api/v1/seller/questions", h.listAllQuestions)
		r.Post("/api/v1/seller/questions/{id}/answer", h.answerQuestion)
		// Phase S6: commission finance report (JSON + CSV export).
		r.Get("/api/v1/seller/finance", h.sellerFinance)
		r.Get("/api/v1/seller/finance.csv", h.sellerFinanceCSV)
		// Phase S5: store-wide listing + merchant reply on a review.
		r.Get("/api/v1/seller/reviews", h.sellerReviewsList)
		r.Post("/api/v1/seller/reviews/{id}/reply", h.addSellerReply)
		// Chat consultant: SSE stream, optional (nil assistant disables it).
		if assistant != nil {
			r.Post("/api/v1/assistant/chat", h.assistantChat)
			r.Get("/api/v1/assistant/config", h.assistantConfig)
		}
		// Writes: the checkout saga, no degradation.
		r.Post("/api/v1/orders", h.createOrder)
		// Order history for the signed-in customer (Bearer token).
		r.Get("/api/v1/orders", h.myOrders)
		r.Get("/api/v1/orders/{id}", h.getOrder)
		// Cart: anonymous sessions via X-Session-Id (auth upgrades them to
		// user carts in a later stage).
		r.Post("/api/v1/cart/items", h.addToCart)
		r.Get("/api/v1/cart", h.getCart)
		r.Delete("/api/v1/cart/items", h.removeCartItem)
		// Phase C: exact quantity control for a cart line.
		r.Patch("/api/v1/cart/items", h.setCartQuantity)
		r.Delete("/api/v1/cart", h.clearCart)
		// Sign-in flow: move the guest cart into the user's cart.
		r.Post("/api/v1/cart/merge", h.mergeCart)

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
