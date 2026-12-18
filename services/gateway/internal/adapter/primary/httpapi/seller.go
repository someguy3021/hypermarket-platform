package httpapi

// Seller cabinet API (seller platform S2): role=seller guard, merchant
// identity resolution and per-merchant data surfaces. Every handler
// degrades the same way the storefront reads do.

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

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
	SKU         string `json:"sku"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Brand       string `json:"brand"`
	Category    string `json:"category"`
	ImageURL    string `json:"image_url"`
	PriceMinor  int64  `json:"price_minor"`
	Currency    string `json:"currency"`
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

// sellerFinance implements GET /api/v1/seller/finance — the commission
// report (S6): one page of settled lines plus the grand totals.
func (h *handlers) sellerFinance(w http.ResponseWriter, r *http.Request) {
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
	if perr != nil || limit <= 0 || limit > 200 {
		limit = 50
	}
	rep, err := h.checkout.SellerFinance(r.Context(), m.ID, r.URL.Query().Get("cursor"), limit)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "finance unavailable"})
		return
	}
	if rep.Lines == nil {
		rep.Lines = []viewcheckout.FinanceLine{}
	}
	writeJSON(w, http.StatusOK, rep)
}

// sellerFinanceCSV implements GET /api/v1/seller/finance.csv — the same
// report as a UTF-8 spreadsheet download (BOM included for Excel).
func (h *handlers) sellerFinanceCSV(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sellerIdentity(w, r)
	if !ok {
		return
	}
	m, err := h.svc.GetMyMerchant(r.Context(), userID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "merchant unavailable"})
		return
	}
	rep, err := h.checkout.SellerFinance(r.Context(), m.ID, r.URL.Query().Get("cursor"), 200)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "finance unavailable"})
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="finance-report.csv"`)
	// UTF-8 BOM: Excel otherwise reads Cyrillic titles as mojibake.
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	// RFC 4180 quoting by hand: encoding/csv is outside the primary
	// adapter's arch-model allowlist, and one quote/comma/newline rule
	// does not justify widening the boundary.
	row := func(fields ...string) {
		for i, f := range fields {
			if strings.ContainsAny(f, ",\"") {
				fields[i] = "\"" + strings.ReplaceAll(f, "\"", "\"\"") + "\""
			}
		}
		_, _ = w.Write([]byte(strings.Join(fields, ",") + "\r\n"))
	}
	row("order_id", "created_at", "sku", "title", "quantity",
		"revenue_minor", "commission_percent", "platform_fee_minor", "payout_minor", "order_status")
	for _, l := range rep.Lines {
		row(l.OrderID, l.CreatedAt, l.SKU, l.Title, fmt.Sprint(l.Quantity),
			fmt.Sprint(l.RevenueMinor), fmt.Sprint(l.CommissionPercent),
			fmt.Sprint(l.FeeMinor), fmt.Sprint(l.PayoutMinor), l.OrderStatus)
	}
	row("ИТОГО", "", "", "",
		fmt.Sprint(rep.Totals.PaidLines),
		fmt.Sprint(rep.Totals.RevenueMinor), "",
		fmt.Sprint(rep.Totals.FeesMinor), fmt.Sprint(rep.Totals.PayoutMinor), rep.Totals.Currency)
}

// createSellerBanner implements POST /api/v1/seller/banners — the
// self-serve carousel slot (S7).
func (h *handlers) createSellerBanner(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sellerIdentity(w, r)
	if !ok {
		return
	}
	m, err := h.svc.GetMyMerchant(r.Context(), userID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "merchant unavailable"})
		return
	}
	var body struct {
		Title     string `json:"title"`
		Subtitle  string `json:"subtitle"`
		CTAHref   string `json:"cta_href"`
		ColorFrom string `json:"color_from"`
		ColorTo   string `json:"color_to"`
	}
	if err := jsonDecode(r, &body); err != nil || body.Title == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "title is required"})
		return
	}
	if body.CTAHref == "" {
		body.CTAHref = "/"
	}
	if body.ColorFrom == "" {
		body.ColorFrom = "#6366f1"
	}
	if body.ColorTo == "" {
		body.ColorTo = "#8b5cf6"
	}
	b, err := h.svc.CreateBanner(r.Context(), view.Banner{
		MerchantID: m.ID,
		Title:      body.Title,
		Subtitle:   body.Subtitle,
		CTAHref:    body.CTAHref,
		ColorFrom:  body.ColorFrom,
		ColorTo:    body.ColorTo,
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "banner unavailable"})
		return
	}
	writeJSON(w, http.StatusCreated, b)
}

// listSellerBanners implements GET /api/v1/seller/banners — the seller's
// slots with impressions/clicks stats (S7).
func (h *handlers) listSellerBanners(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.sellerIdentity(w, r)
	if !ok {
		return
	}
	m, err := h.svc.GetMyMerchant(r.Context(), userID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "merchant unavailable"})
		return
	}
	items, err := h.svc.MerchantBanners(r.Context(), m.ID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "banners unavailable"})
		return
	}
	if items == nil {
		items = []view.Banner{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"banners": items})
}

// boostSellerProduct implements POST /api/v1/seller/products/{id}/boost
// — paid promotion (S7): {days} clamped to 1..30 by the catalog service.
func (h *handlers) boostSellerProduct(w http.ResponseWriter, r *http.Request) {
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
		Days int `json:"days"`
	}
	if err := jsonDecode(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}
	p, err := h.svc.Boost(r.Context(), id, m.ID, body.Days)
	switch {
	case errors.Is(err, view.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "product not found or not yours"})
	case errors.Is(err, viewcatalog.ErrInvalidQuery):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case err != nil:
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "boost unavailable"})
	default:
		writeJSON(w, http.StatusOK, toProductDTO(p))
	}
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
