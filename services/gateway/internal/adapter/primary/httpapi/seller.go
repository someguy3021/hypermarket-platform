package httpapi

// Seller cabinet API (seller platform S2): role=seller guard, merchant
// identity resolution and per-merchant data surfaces. Every handler
// degrades the same way the storefront reads do.

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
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

// listSellerProducts implements GET /api/v1/seller/products.
func (h *handlers) listSellerProducts(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sellerIdentity(w, r)
	if !ok {
		return
	}
	m, err := h.svc.GetMyMerchant(r.Context(), userID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "merchant unavailable"})
		return
	}
	limit, perr := strconv.Atoi(r.URL.Query().Get("limit"))
	if perr != nil || limit <= 0 || limit > 50 {
		limit = 20
	}
	page, err := h.svc.ListByMerchant(r.Context(), m.ID, r.URL.Query().Get("cursor"), limit)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "products unavailable"})
		return
	}
	out := make([]productDTO, 0, len(page.Items))
	for _, p := range page.Items {
		out = append(out, toProductDTO(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"products": out, "next_cursor": page.NextCursor})
}

type sellerProductRequest struct {
	SKU          string `json:"sku"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	Brand        string `json:"brand"`
	Category     string `json:"category"`
	ImageURL     string `json:"image_url"`
	PriceMinor   int64  `json:"price_minor"`
	Currency     string `json:"currency"`
}

// createSellerProduct implements POST /api/v1/seller/products.
func (h *handlers) createSellerProduct(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sellerIdentity(w, r)
	if !ok {
		return
	}
	m, err := h.svc.GetMyMerchant(r.Context(), userID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "merchant unavailable"})
		return
	}
	var body sellerProductRequest
	if err := jsonDecode(r, &body); err != nil || body.SKU == "" || body.Title == "" || body.PriceMinor <= 0 {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "sku, title and positive price are required"})
		return
	}
	if body.Currency == "" {
		body.Currency = "RUB"
	}
	if body.Brand == "" {
		body.Brand = m.Title
	}
	if body.Category == "" {
		body.Category = "Прочее"
	}
	p, err := h.svc.CreateProduct(r.Context(), view.Product{
		SKU:         body.SKU,
		Title:       body.Title,
		Description: body.Description,
		Brand:       body.Brand,
		Category:    body.Category,
		ImageURL:    body.ImageURL,
		Price:       view.Money{MinorUnits: body.PriceMinor, Currency: body.Currency},
		MerchantID:  m.ID,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, toProductDTO(p))
}

// updateSellerProduct implements PATCH /api/v1/seller/products/{id} —
// ownership scoped by the merchant resolved from the seller identity.
func (h *handlers) updateSellerProduct(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sellerIdentity(w, r)
	if !ok {
		return
	}
	m, err := h.svc.GetMyMerchant(r.Context(), userID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "merchant unavailable"})
		return
	}
	id := chi.URLParam(r, "id")
	var body struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		PriceMinor  int64  `json:"price_minor"`
	}
	if err := jsonDecode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}
	p, err := h.svc.UpdateProduct(r.Context(), view.Product{
		ID:          id,
		MerchantID:  m.ID,
		Title:       body.Title,
		Description: body.Description,
		Price:       view.Money{MinorUnits: body.PriceMinor, Currency: "RUB"},
	})
	switch {
	case errors.Is(err, view.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "product not found or not yours"})
	case errors.Is(err, viewcatalog.ErrInvalidQuery):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case err != nil:
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "upstream unavailable"})
	default:
		writeJSON(w, http.StatusOK, toProductDTO(p))
	}
}
