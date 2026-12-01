package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
)

func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	limit, err := strconv.Atoi(q.Get("limit"))
	if err != nil && q.Get("limit") != "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "limit must be an integer"})
		return
	}

	page, err := h.svc.List(r.Context(), viewcatalog.Query{
		Category: q.Get("category"),
		Cursor:   q.Get("cursor"),
		Limit:    limit,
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
	writeJSON(w, http.StatusOK, toListDTO(page))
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
		writeJSON(w, http.StatusOK, toProductDTO(p))
	}
}

type errorResponse struct {
	Error string `json:"error"`
}
