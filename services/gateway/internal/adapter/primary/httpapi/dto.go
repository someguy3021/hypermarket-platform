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
	ID              string              `json:"id"`
	SKU             string              `json:"sku"`
	Title           string              `json:"title"`
	Description     string              `json:"description"`
	Brand           string              `json:"brand"`
	Category        string              `json:"category"`
	Price           moneyDTO            `json:"price"`
	ImageURL        string              `json:"image_url"`
	DiscountPercent int32               `json:"discount_percent,omitempty"`
	MerchantID      string              `json:"merchant_id,omitempty"`
	BoostUntil      string              `json:"boost_until,omitempty"`
	// Attributes are filled only by the single-product read (GetProduct);
	// list responses keep them out to stay lean.
	Attributes []productAttributeDTO `json:"attributes,omitempty"`
}

// productAttributeDTO is one display attribute: localized title plus the
// storefront-ready value string.
type productAttributeDTO struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Display string `json:"display"`
}

type listResponse struct {
	Items      []productDTO `json:"items"`
	NextCursor string       `json:"next_cursor,omitempty"`
	// Degraded=true: catalog was unavailable, items are empty and the
	// storefront must render its fallback banner.
	Degraded bool `json:"degraded"`
}

func toProductDTO(p view.Product) productDTO {
	attrs := make([]productAttributeDTO, 0, len(p.Attributes))
	for _, a := range p.Attributes {
		attrs = append(attrs, productAttributeDTO{Key: a.Key, Title: a.Title, Display: a.Display})
	}
	return productDTO{
		ID:          p.ID,
		SKU:         p.SKU,
		Title:       p.Title,
		Description: p.Description,
		Brand:       p.Brand,
		Category:    p.Category,
		Price:       moneyDTO{MinorUnits: p.Price.MinorUnits, Currency: p.Price.Currency},
		ImageURL:    p.ImageURL,
		MerchantID:  p.MerchantID,
		BoostUntil:  p.BoostUntil,
		Attributes:  attrs,
	}
}

func toListDTO(p viewcatalog.Page) listResponse {
	out := listResponse{Items: make([]productDTO, 0, len(p.Items)), NextCursor: p.NextCursor, Degraded: p.Degraded}
	for _, it := range p.Items {
		out.Items = append(out.Items, toProductDTO(it))
	}
	return out
}

type facetValueDTO struct {
	Label string      `json:"label"`
	Count int64       `json:"count"`
	Value view.Value  `json:"value"`
}

type facetDTO struct {
	Key    string           `json:"key"`
	Title  string           `json:"title"`
	Values []facetValueDTO  `json:"values"`
}

type searchResponse struct {
	Items      []productDTO `json:"items"`
	Total      int64        `json:"total"`
	Facets     []facetDTO   `json:"facets"`
	NextCursor string       `json:"next_cursor,omitempty"`
	// Degraded=true: catalog was unavailable, items are empty and the
	// storefront must render its fallback banner.
	Degraded bool `json:"degraded"`
}

func toSearchDTO(page viewcatalog.SearchPage) searchResponse {
	facets := make([]facetDTO, 0, len(page.Facets))
	for _, f := range page.Facets {
		values := make([]facetValueDTO, 0, len(f.Values))
		for _, v := range f.Values {
			values = append(values, facetValueDTO{Label: v.Label, Count: v.Count, Value: v.Value})
		}
		facets = append(facets, facetDTO{Key: f.Key, Title: f.Title, Values: values})
	}
	items := make([]productDTO, 0, len(page.Items))
	for _, p := range page.Items {
		items = append(items, toProductDTO(p))
	}
	return searchResponse{
		Items:      items,
		Total:      page.Total,
		Facets:     facets,
		NextCursor: page.NextCursor,
		Degraded:   page.Degraded,
	}
}
