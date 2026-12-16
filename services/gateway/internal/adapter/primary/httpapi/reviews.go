package httpapi

import (
	"net/http"
	"strconv"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewreviews"
)

type reviewDTO struct {
	ID        string `json:"id"`
	SKU       string `json:"sku"`
	Author    string `json:"author"`
	Rating    int    `json:"rating"`
	Text      string `json:"text"`
	CreatedAt string `json:"created_at"`
}

func toReviewDTO(r viewreviews.Review) reviewDTO {
	return reviewDTO{
		ID:        r.ID,
		SKU:       r.SKU,
		Author:    r.Author,
		Rating:    r.Rating,
		Text:      r.Text,
		CreatedAt: r.CreatedAt,
	}
}

// productReviews serves GET /api/v1/products/{id}/reviews — the product's
// sku arrives as a query parameter (the storefront card page knows it).
func (h *handlers) productReviews(w http.ResponseWriter, r *http.Request) {
	sku := r.URL.Query().Get("sku")
	if sku == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "sku is required"})
		return
	}
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil && r.URL.Query().Get("limit") != "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "limit must be an integer"})
		return
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	page, err := h.reviews.List(r.Context(), sku, r.URL.Query().Get("cursor"), limit)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request"})
		return
	}
	out := make([]reviewDTO, 0, len(page.Reviews))
	for _, rv := range page.Reviews {
		out = append(out, toReviewDTO(rv))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reviews":     out,
		"next_cursor": page.NextCursor,
	})
}

// productRating serves GET /api/v1/products/{id}/rating.
func (h *handlers) productRating(w http.ResponseWriter, r *http.Request) {
	sku := r.URL.Query().Get("sku")
	if sku == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "sku is required"})
		return
	}
	rating, err := h.reviews.Rating(r.Context(), sku)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"average": rating.Average,
		"count":   rating.Count,
	})
}

type addReviewRequest struct {
	SKU    string `json:"sku"`
	Author string `json:"author"`
	Rating int32  `json:"rating"`
	Text   string `json:"text"`
}

// addReview handles POST /api/v1/reviews — the storefront card page form.
func (h *handlers) addReview(w http.ResponseWriter, r *http.Request) {
	var body addReviewRequest
	if err := jsonDecode(r, &body); err != nil || body.SKU == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "sku, rating and text are required"})
		return
	}
	rv, err := h.reviews.Add(r.Context(), body.SKU, body.Author, body.Rating, body.Text)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, toReviewDTO(rv))
}
