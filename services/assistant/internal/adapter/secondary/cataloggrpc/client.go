// Package cataloggrpc is the assistant's secondary adapter for the catalog
// service: search, product lookup and the category tree over hm.catalog.v1.
package cataloggrpc

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"

	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	usecase "github.com/someguy3021/hypermarket-platform/services/assistant/internal/usecase/assistant"
)

// Client implements usecase.CatalogPort.
type Client struct {
	conn    *grpc.ClientConn
	catalog catalogv1.CatalogServiceClient
	timeout time.Duration
}

// New dials the catalog service.
func New(addr string, timeout time.Duration) (*Client, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), // cluster-internal traffic
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("cataloggrpc: dial: %w", err)
	}
	return &Client{conn: conn, catalog: catalogv1.NewCatalogServiceClient(conn), timeout: timeout}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

// Search implements usecase.CatalogPort.
func (c *Client) Search(ctx context.Context, q usecase.SearchQuery) (usecase.SearchResult, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req := &catalogv1.SearchProductsRequest{
		Query:     q.Query,
		CategoryId: q.CategoryID,
		PageSize:  int32(q.Limit),
	}
	if q.Filters != nil {
		req.Filters = map[string]*catalogv1.AttributeValue{}
		for key, v := range q.Filters {
			req.Filters[key] = toProtoValue(v)
		}
	}

	resp, err := c.catalog.SearchProducts(ctx, req)
	if err != nil {
		return usecase.SearchResult{}, fmt.Errorf("cataloggrpc: search: %w", err)
	}
	items := make([]usecase.Product, 0, len(resp.GetProducts()))
	for _, p := range resp.GetProducts() {
		items = append(items, toProduct(p))
	}
	return usecase.SearchResult{Items: items, Total: resp.GetTotal()}, nil
}

// Get implements usecase.CatalogPort.
func (c *Client) Get(ctx context.Context, id string) (usecase.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.GetProduct(ctx, &catalogv1.GetProductRequest{Id: id})
	if err != nil {
		return usecase.Product{}, fmt.Errorf("cataloggrpc: get: %w", err)
	}
	return toProduct(resp.GetProduct()), nil
}

// Categories implements usecase.CatalogPort.
func (c *Client) Categories(ctx context.Context) ([]usecase.Category, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.ListCategories(ctx, &catalogv1.ListCategoriesRequest{})
	if err != nil {
		return nil, fmt.Errorf("cataloggrpc: categories: %w", err)
	}
	roots := make([]usecase.Category, 0, len(resp.GetCategories()))
	for _, cat := range resp.GetCategories() {
		roots = append(roots, toCategory(cat))
	}
	return roots, nil
}

func toProduct(p *catalogv1.Product) usecase.Product {
	if p == nil {
		return usecase.Product{}
	}
	out := usecase.Product{
		ID:          p.GetId(),
		SKU:         p.GetSku(),
		Title:       p.GetTitle(),
		Description: p.GetDescription(),
		Brand:       p.GetBrand(),
		Category:    p.GetCategory(),
		PriceMinor:  p.GetPrice().GetMinorUnits(),
		Currency:    p.GetPrice().GetCurrencyCode(),
		ImageURL:    p.GetImageUrl(),
	}
	if len(p.GetAttributes()) > 0 {
		out.Attributes = make(map[string]usecase.Value, len(p.GetAttributes()))
		for _, a := range p.GetAttributes() {
			out.Attributes[a.GetKey()] = fromProtoValue(a.GetValue())
		}
	}
	return out
}

func toCategory(c *catalogv1.Category) usecase.Category {
	if c == nil {
		return usecase.Category{}
	}
	out := usecase.Category{
		ID:       c.GetId(),
		ParentID: c.GetParentId(),
		Slug:     c.GetSlug(),
		Title:    c.GetTitle(),
	}
	for _, child := range c.GetChildren() {
		out.Children = append(out.Children, toCategory(child))
	}
	return out
}

func fromProtoValue(v *catalogv1.AttributeValue) usecase.Value {
	switch v.GetValue().(type) {
	case *catalogv1.AttributeValue_StringValue:
		return usecase.Value{Kind: "string", String: v.GetStringValue()}
	case *catalogv1.AttributeValue_NumberValue:
		return usecase.Value{Kind: "number", Number: v.GetNumberValue()}
	case *catalogv1.AttributeValue_BoolValue:
		return usecase.Value{Kind: "bool", Bool: v.GetBoolValue()}
	default:
		return usecase.Value{}
	}
}

func toProtoValue(v usecase.Value) *catalogv1.AttributeValue {
	switch v.Kind {
	case "number":
		return &catalogv1.AttributeValue{Value: &catalogv1.AttributeValue_NumberValue{NumberValue: v.Number}}
	case "bool":
		return &catalogv1.AttributeValue{Value: &catalogv1.AttributeValue_BoolValue{BoolValue: v.Bool}}
	default:
		return &catalogv1.AttributeValue{Value: &catalogv1.AttributeValue_StringValue{StringValue: v.String}}
	}
}

var _ usecase.CatalogPort = (*Client)(nil)
