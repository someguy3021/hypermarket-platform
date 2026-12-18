package grpcapi

import (
	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
)

func toProtoBanner(b taxonomy.PromoBanner) *catalogv1.PromoBanner {
	return &catalogv1.PromoBanner{
		Id:          b.ID,
		MerchantId:  b.MerchantID,
		Title:       b.Title,
		Subtitle:    b.Subtitle,
		CtaHref:     b.CTAHref,
		ColorFrom:   b.ColorFrom,
		ColorTo:     b.ColorTo,
		Active:      b.Active,
		Impressions: b.Impressions,
		Clicks:      b.Clicks,
	}
}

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
