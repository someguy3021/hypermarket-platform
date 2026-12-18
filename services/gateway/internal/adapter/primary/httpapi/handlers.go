package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
)

// activeBanners implements GET /api/v1/banners — the storefront carousel
// feed; each serve counts one impression (S7).
func (h *handlers) activeBanners(w http.ResponseWriter, r *http.Request) {
	limit, perr := strconv.Atoi(r.URL.Query().Get("limit"))
	if perr != nil || limit <= 0 || limit > 10 {
		limit = 5
	}
	items, err := h.svc.ActiveBanners(r.Context(), limit)
	if err != nil {
		// The carousel is decorative: degrade to empty instead of an error.
		items = []view.Banner{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"banners": items})
}

// trackBannerClick implements POST /api/v1/banners/{id}/click — the
// public CTA click counter (S7).
func (h *handlers) trackBannerClick(w http.ResponseWriter, r *http.Request) {
	clicks, err := h.svc.TrackBannerClick(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "click unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"clicks": clicks})
}

func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	// Hybrid search path (stage E4): q/category_id switch to the faceted
	// SearchProducts call; plain browsing keeps the keyset List.
	if q.Get("q") != "" || q.Get("category_id") != "" {
		h.search(w, r, q)
		return
	}

	limit, err := strconv.Atoi(q.Get("limit"))
	if err != nil && q.Get("limit") != "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "limit must be an integer"})
		return
	}

	page, err := h.svc.List(r.Context(), viewcatalog.Query{
		Category:   q.Get("category"),
		Cursor:     q.Get("cursor"),
		Limit:      limit,
		BoostFirst: q.Get("boost_first") == "1",
	})
	if errors.Is(err, viewcatalog.ErrInvalidQuery) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request"})
		return
	}
	if err != nil {
		h.log.Error("list failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "upstream unavailable"})
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	if page.Degraded {
		w.Header().Set("X-Degraded", "true")
	}
	out := toListDTO(page)
	h.attachPromos(r.Context(), out.Items)
	writeJSON(w, http.StatusOK, out)
}

// search serves the hybrid faceted search page. Facet filters arrive as
// repeated `filter.<key>=<value>` query params (string/enum values on this
// surface; typed numeric/boolean filters belong to the assistant tier).
func (h *handlers) search(w http.ResponseWriter, r *http.Request, q url.Values) {
	limit, err := strconv.Atoi(q.Get("limit"))
	if err != nil && q.Get("limit") != "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "limit must be an integer"})
		return
	}

	filters := map[string]view.Value{}
	for key, values := range q {
		if !strings.HasPrefix(key, "filter.") || len(values) == 0 || values[0] == "" {
			continue
		}
		filters[strings.TrimPrefix(key, "filter.")] = view.Value{Kind: "string", String: values[0]}
	}

	page, err := h.svc.Search(r.Context(), viewcatalog.SearchQuery{
		QueryText:  q.Get("q"),
		CategoryID: q.Get("category_id"),
		Sort:       q.Get("sort"),
		Filters:    filters,
		Cursor:     q.Get("cursor"),
		Limit:      limit,
	})
	if errors.Is(err, viewcatalog.ErrInvalidQuery) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid search request"})
		return
	}
	if err != nil {
		h.log.Error("search failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "upstream unavailable"})
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	if page.Degraded {
		w.Header().Set("X-Degraded", "true")
	}
	out := toSearchDTO(page)
	h.attachPromos(r.Context(), out.Items)
	writeJSON(w, http.StatusOK, out)
}

// similar serves the "similar products" block for a product card. Catalog
// trouble degrades to an empty list — the storefront renders nothing.
func (h *handlers) similar(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	items, err := h.svc.Similar(r.Context(), id, 5)
	if errors.Is(err, viewcatalog.ErrInvalidQuery) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request"})
		return
	}
	if err != nil {
		h.log.Error("similar failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "upstream unavailable"})
		return
	}
	out := make([]productDTO, 0, len(items))
	for _, p := range items {
		out = append(out, toProductDTO(p))
	}
	h.attachPromos(r.Context(), out)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// orderedWith serves the "often ordered with" block: checkout co-occurrence
// enriched through the catalog. Any upstream trouble degrades to an empty
// list — the block simply does not render.
func (h *handlers) orderedWith(w http.ResponseWriter, r *http.Request) {
	sku := chi.URLParam(r, "sku")
	out := make([]productDTO, 0, 5)

	skus, err := h.checkout.FrequentlyOrderedWith(r.Context(), sku, 5)
	if err == nil && len(skus) > 0 {
		items, err := h.svc.GetBySkus(r.Context(), skus)
		if err == nil {
			for _, p := range items {
				out = append(out, toProductDTO(p))
			}
			h.attachPromos(r.Context(), out)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// bySkus implements GET /api/v1/products/by-skus?skus=a,b,c — batch lookup
// for the storefront cart: SKU-only cart lines enrich into full cards.
// Catalog trouble degrades to an empty list (the cart falls back to bare
// SKU lines instead of breaking).
func (h *handlers) bySkus(w http.ResponseWriter, r *http.Request) {
	raw := strings.Split(r.URL.Query().Get("skus"), ",")
	clean := make([]string, 0, len(raw))
	for _, s := range raw {
		if s = strings.TrimSpace(s); s != "" {
			clean = append(clean, s)
		}
	}
	if len(clean) == 0 {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "skus are required"})
		return
	}
	if len(clean) > 30 {
		clean = clean[:30]
	}
	items, err := h.svc.GetBySkus(r.Context(), clean)
	if errors.Is(err, viewcatalog.ErrInvalidQuery) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request"})
		return
	}
	if err != nil {
		h.log.Error("by skus failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "upstream unavailable"})
		return
	}
	out := make([]productDTO, 0, len(items))
	for _, p := range items {
		out = append(out, toProductDTO(p))
	}
	h.attachPromos(r.Context(), out)
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	p, err := h.svc.Get(r.Context(), id)
	switch {
	case errors.Is(err, view.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "product not found"})
	case errors.Is(err, viewcatalog.ErrInvalidQuery):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request"})
	case err != nil:
		h.log.Error("get failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "upstream unavailable"})
	default:
		dto := toProductDTO(p)
		h.attachPromos(r.Context(), []productDTO{dto})
		writeJSON(w, http.StatusOK, dto)
	}
}

type errorResponse struct {
	Error string `json:"error"`
}
