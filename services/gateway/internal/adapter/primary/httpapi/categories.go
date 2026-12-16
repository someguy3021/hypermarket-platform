package httpapi

import (
	"net/http"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

// categoryDTO is the storefront wire form of a category tree node.
type categoryDTO struct {
	ID       string        `json:"id"`
	ParentID string        `json:"parent_id,omitempty"`
	Slug     string        `json:"slug"`
	Title    string        `json:"title"`
	Children []categoryDTO `json:"children,omitempty"`
}

func toCategoryDTO(c view.Category) categoryDTO {
	children := make([]categoryDTO, 0, len(c.Children))
	for _, ch := range c.Children {
		children = append(children, toCategoryDTO(ch))
	}
	return categoryDTO{
		ID:       c.ID,
		ParentID: c.ParentID,
		Slug:     c.Slug,
		Title:    c.Title,
		Children: children,
	}
}

// categories serves GET /api/v1/categories — the whole tree, roots nested.
func (h *handlers) categories(w http.ResponseWriter, r *http.Request) {
	roots, err := h.svc.Categories(r.Context())
	if err != nil {
		h.log.Error("categories failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "catalog unavailable"})
		return
	}
	out := make([]categoryDTO, 0, len(roots))
	for _, c := range roots {
		out = append(out, toCategoryDTO(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": out})
}
