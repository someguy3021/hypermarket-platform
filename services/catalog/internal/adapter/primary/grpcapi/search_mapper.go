package grpcapi

import (
	"context"

	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

// ListCategories returns the category tree (roots with children nested).
func (s *Server) ListCategories(ctx context.Context, _ *catalogv1.ListCategoriesRequest) (*catalogv1.ListCategoriesResponse, error) {
	roots, err := s.svc.Categories(ctx)
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &catalogv1.ListCategoriesResponse{
		Categories: toProtoCategories(roots),
	}, nil
}

// SearchProducts runs one hybrid faceted search page.
func (s *Server) SearchProducts(ctx context.Context, req *catalogv1.SearchProductsRequest) (*catalogv1.SearchProductsResponse, error) {
	offset, err := catalog.DecodeSearchOffset(req.GetPageToken())
	if err != nil {
		return nil, mapError(s.log, err)
	}

	q := catalog.SearchQuery{
		Query:      req.GetQuery(),
		CategoryID: req.GetCategoryId(),
		Sort:       toUsecaseSort(req.GetSort()),
		Offset:     offset,
		Limit:      int(req.GetPageSize()),
	}
	if req.GetFilters() != nil {
		q.Filters = make(map[string]taxonomy.AttributeValue, len(req.GetFilters()))
		for key, v := range req.GetFilters() {
			q.Filters[key] = fromProtoValue(v)
		}
	}
	if pm := req.GetPriceMin(); pm != nil {
		q.PriceMin = &product.Money{MinorUnits: pm.GetMinorUnits(), Currency: pm.GetCurrencyCode()}
	}
	if px := req.GetPriceMax(); px != nil {
		q.PriceMax = &product.Money{MinorUnits: px.GetMinorUnits(), Currency: px.GetCurrencyCode()}
	}

	res, err := s.svc.Search(ctx, q)
	if err != nil {
		return nil, mapError(s.log, err)
	}

	products := make([]*catalogv1.Product, 0, len(res.Items))
	for _, p := range res.Items {
		products = append(products, toProtoProduct(p))
	}
	facets := make([]*catalogv1.Facet, 0, len(res.Facets))
	for _, f := range res.Facets {
		facets = append(facets, toProtoFacet(f))
	}
	return &catalogv1.SearchProductsResponse{
		Products:      products,
		Facets:        facets,
		Total:         res.Total,
		NextPageToken: res.NextCursor,
	}, nil
}

func toUsecaseSort(sort catalogv1.Sort) catalog.Sort {
	switch sort {
	case catalogv1.Sort_SORT_PRICE_ASC:
		return catalog.SortPriceAsc
	case catalogv1.Sort_SORT_PRICE_DESC:
		return catalog.SortPriceDesc
	case catalogv1.Sort_SORT_NEWEST:
		return catalog.SortNewest
	default:
		return catalog.SortRelevance
	}
}

// fromProtoValue converts the proto oneof into the domain value; the kind
// comes from which oneof arm is set, never from client-declared types.
func fromProtoValue(v *catalogv1.AttributeValue) taxonomy.AttributeValue {
	switch v.GetValue().(type) {
	case *catalogv1.AttributeValue_StringValue:
		return taxonomy.NewStringValue(v.GetStringValue())
	case *catalogv1.AttributeValue_NumberValue:
		return taxonomy.NewNumberValue(v.GetNumberValue())
	case *catalogv1.AttributeValue_BoolValue:
		return taxonomy.NewBoolValue(v.GetBoolValue())
	default:
		return taxonomy.AttributeValue{}
	}
}

func toProtoValue(v taxonomy.AttributeValue) *catalogv1.AttributeValue {
	switch v.Kind {
	case taxonomy.TypeEnum, taxonomy.TypeString:
		return &catalogv1.AttributeValue{Value: &catalogv1.AttributeValue_StringValue{StringValue: v.String}}
	case taxonomy.TypeNumber:
		return &catalogv1.AttributeValue{Value: &catalogv1.AttributeValue_NumberValue{NumberValue: v.Number}}
	case taxonomy.TypeBool:
		return &catalogv1.AttributeValue{Value: &catalogv1.AttributeValue_BoolValue{BoolValue: v.Bool}}
	default:
		return nil
	}
}

func toProtoCategories(roots []taxonomy.Category) []*catalogv1.Category {
	out := make([]*catalogv1.Category, 0, len(roots))
	for _, c := range roots {
		out = append(out, toProtoCategory(c))
	}
	return out
}

func toProtoCategory(c taxonomy.Category) *catalogv1.Category {
	return &catalogv1.Category{
		Id:       c.ID,
		ParentId: c.ParentID,
		Slug:     c.Slug,
		Title:    c.Title,
		Children: toProtoCategories(c.Children),
	}
}

func toProtoFacet(f catalog.Facet) *catalogv1.Facet {
	values := make([]*catalogv1.FacetValue, 0, len(f.Values))
	for _, v := range f.Values {
		values = append(values, &catalogv1.FacetValue{
			Value: toProtoValue(v.Value),
			Label: v.Label,
			Count: int32(v.Count),
		})
	}
	return &catalogv1.Facet{Key: f.Key, Title: f.Title, Values: values}
}
