package httpapi

import (
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
)

// moneyDTO is the wire form of a price: minor units keep money float-free.
type moneyDTO struct {
	MinorUnits int64  `json:"minor_units"`
	Currency   string `json:"currency"`
}

type productDTO struct {
	ID              string   `json:"id"`
	SKU             string   `json:"sku"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	Brand           string   `json:"brand"`
	Category        string   `json:"category"`
	Price           moneyDTO `json:"price"`
	ImageURL        string   `json:"image_url"`
	DiscountPercent int32    `json:"discount_percent,omitempty"`
}

type listResponse struct {
	Items      []productDTO `json:"items"`
	NextCursor string       `json:"next_cursor,omitempty"`
	// Degraded=true: catalog was unavailable, items are empty and the
	// storefront must render its fallback banner.
	Degraded bool `json:"degraded"`
}

func toProductDTO(p view.Product) productDTO {
	return productDTO{
		ID:          p.ID,
		SKU:         p.SKU,
		Title:       p.Title,
		Description: p.Description,
		Brand:       p.Brand,
		Category:    p.Category,
		Price:       moneyDTO{MinorUnits: p.Price.MinorUnits, Currency: p.Price.Currency},
		ImageURL:    p.ImageURL,
	}
}

func toListDTO(p viewcatalog.Page) listResponse {
	out := listResponse{Items: make([]productDTO, 0, len(p.Items)), NextCursor: p.NextCursor, Degraded: p.Degraded}
	for _, it := range p.Items {
		out.Items = append(out.Items, toProductDTO(it))
	}
	return out
}
