package grpcapi

import (
	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
)

func toProtoProduct(p product.Product) *catalogv1.Product {
	var attrs map[string]*catalogv1.AttributeValue
	if len(p.Attributes) > 0 {
		attrs = make(map[string]*catalogv1.AttributeValue, len(p.Attributes))
		for key, v := range p.Attributes {
			if pv := toProtoValue(v); pv != nil {
				attrs[key] = pv
			}
		}
	}
	return &catalogv1.Product{
		Id:          p.ID,
		Sku:         p.SKU,
		Title:       p.Title,
		Description: p.Description,
		Brand:       p.Brand,
		Category:    p.Category,
		Price: &catalogv1.Money{
			MinorUnits:   p.Price.MinorUnits,
			CurrencyCode: p.Price.Currency,
		},
		ImageUrl:   p.ImageURL,
		Attributes: attrs,
	}
}
