package grpcapi

import (
	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
)

func toProtoProduct(p product.Product) *catalogv1.Product {
	attrs := make([]*catalogv1.ProductAttribute, 0, len(p.AttributeList))
	for _, a := range p.AttributeList {
		pv := toProtoValue(a.Value)
		if pv == nil {
			continue
		}
		attrs = append(attrs, &catalogv1.ProductAttribute{
			Key:          a.Key,
			Title:        a.Title,
			Value:        pv,
			ValueDisplay: a.Display,
		})
	}
	return &catalogv1.Product{
		Id:          p.ID,
		Sku:         p.SKU,
		MerchantId:  p.MerchantID,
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
		BoostUntil: p.BoostUntil,
	}
}
