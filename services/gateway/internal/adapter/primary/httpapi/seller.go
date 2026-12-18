package httpapi

// Seller cabinet API (seller platform S2): role=seller guard, merchant
// identity resolution and per-merchant data surfaces. Every handler
// degrades the same way the storefront reads do.

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
)

// sellerIdentity resolves the JWT identity and enforces role=seller.
// Returns the user id, ok=false writes the 403/401 itself.
func (h *handlers) sellerIdentity(w http.ResponseWriter, r *http.Request) (string, bool) {
	if h.authView == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorResponse{Error: "auth unavailable"})
		return "", false
	}
	id, err := h.authView.IdentityFrom(r.Context(), bearer(r))
	if err != nil || id.UserID == "" {
		writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "sign-in required"})
		return "", false
	}
	if id.Role != "seller" {
		writeJSON(w, http.StatusForbidden, errorResponse{Error: "seller role required"})
		return "", false
	}
	return id.UserID, true
}

// myMerchant implements GET /api/v1/seller/merchant — resolves (and on
// first use claims) the seller's merchant identity.
func (h *handlers) myMerchant(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sellerIdentity(w, r)
	if !ok {
		return
	}
	m, err := h.svc.GetMyMerchant(r.Context(), userID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "merchant unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// sellerStats implements GET /api/v1/seller/stats — 30-day rollup.
func (h *handlers) sellerStats(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sellerIdentity(w, r)
	if !ok {
		return
	}
	m, err := h.svc.GetMyMerchant(r.Context(), userID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "merchant unavailable"})
		return
	}
	st, err := h.checkout.SellerStats(r.Context(), m.ID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "stats unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// sellerOrders implements GET /api/v1/seller/orders.
func (h *handlers) sellerOrders(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sellerIdentity(w, r)
	if !ok {
		return
	}
	m, err := h.svc.GetMyMerchant(r.Context(), userID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "merchant unavailable"})
		return
	}
	orders, next, err := h.checkout.ListSellerOrders(r.Context(), m.ID, r.URL.Query().Get("cursor"), 20)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "orders unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": orders, "next_cursor": next})
}

// setLineShipping implements POST /api/v1/seller/orders/{id}/lines/{sku}/shipping
// — FBS-lite: seller advances the shipping status of one line.
func (h *handlers) setLineShipping(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sellerIdentity(w, r)
	if !ok {
		return
	}
	_ = userID
	orderID := chi.URLParam(r, "id")
	sku := chi.URLParam(r, "sku")
	// The merchant is resolved from the seller identity — a seller can
	// only touch their own lines.
	m, mErr := h.svc.GetMyMerchant(r.Context(), userID)
	if mErr != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "merchant unavailable"})
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := jsonDecode(r, &body); err != nil || body.Status == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "status is required"})
		return
	}
	line, err := h.checkout.SetLineShipping(r.Context(), orderID, sku, m.ID, body.Status)
	switch {
	case errors.Is(err, view.ErrOrderNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "order not found"})
	case errors.Is(err, viewcheckout.ErrInvalidQuery):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case err != nil:
		writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error()})
	default:
		writeJSON(w, http.StatusOK, line)
	}
}
