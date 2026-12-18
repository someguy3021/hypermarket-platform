// Package cataloggrpc is the gateway's secondary adapter for the catalog
// service: it speaks hm.catalog.v1 over gRPC, enforces per-call timeouts and
// translates proto responses into storefront views.
package cataloggrpc

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"

	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
)

// Client implements viewcatalog.CatalogPort.
type Client struct {
	conn    *grpc.ClientConn
	catalog catalogv1.CatalogServiceClient
	timeout time.Duration
}

// New dials the catalog service. grpc.NewClient is lazy; the first call
// surfaces connection errors (the gateway degrades on those).
func New(addr string, timeout time.Duration) (*Client, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), // cluster-internal traffic
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("cataloggrpc: dial: %w", err)
	}
	return &Client{
		conn:    conn,
		catalog: catalogv1.NewCatalogServiceClient(conn),
		timeout: timeout,
	}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) ListProducts(ctx context.Context, q viewcatalog.Query) (viewcatalog.Page, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.ListProducts(ctx, &catalogv1.ListProductsRequest{
		PageSize:   int32(q.Limit),
		PageToken:  q.Cursor,
		Category:   q.Category,
		BoostFirst: q.BoostFirst,
	})
	if err != nil {
		return viewcatalog.Page{}, fmt.Errorf("cataloggrpc: list: %w", err)
	}
	items := make([]view.Product, 0, len(resp.GetProducts()))
	for _, p := range resp.GetProducts() {
		items = append(items, toView(p))
	}
	return viewcatalog.Page{Items: items, NextCursor: resp.GetNextPageToken()}, nil
}

func bannerToView(b *catalogv1.PromoBanner) view.Banner {
	if b == nil {
		return view.Banner{}
	}
	return view.Banner{
		ID:          b.GetId(),
		MerchantID:  b.GetMerchantId(),
		Title:       b.GetTitle(),
		Subtitle:    b.GetSubtitle(),
		CTAHref:     b.GetCtaHref(),
		ColorFrom:   b.GetColorFrom(),
		ColorTo:     b.GetColorTo(),
		Active:      b.GetActive(),
		Impressions: b.GetImpressions(),
		Clicks:      b.GetClicks(),
	}
}

// CreateBanner stores one self-serve promo banner (S7).
func (c *Client) CreateBanner(ctx context.Context, b view.Banner) (view.Banner, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.CreateBanner(ctx, &catalogv1.CreateBannerRequest{
		MerchantId: b.MerchantID,
		Title:      b.Title,
		Subtitle:   b.Subtitle,
		CtaHref:    b.CTAHref,
		ColorFrom:  b.ColorFrom,
		ColorTo:    b.ColorTo,
	})
	if err != nil {
		return view.Banner{}, fmt.Errorf("cataloggrpc: create banner: %w", err)
	}
	return bannerToView(resp.GetBanner()), nil
}

// ListMerchantBanners lists the seller's slots with stats (S7).
func (c *Client) ListMerchantBanners(ctx context.Context, merchantID string) ([]view.Banner, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.ListMerchantBanners(ctx, &catalogv1.ListMerchantBannersRequest{MerchantId: merchantID})
	if err != nil {
		return nil, fmt.Errorf("cataloggrpc: merchant banners: %w", err)
	}
	out := make([]view.Banner, 0, len(resp.GetBanners()))
	for _, b := range resp.GetBanners() {
		out = append(out, bannerToView(b))
	}
	return out, nil
}

// ListActiveBanners serves the carousel feed (S7).
func (c *Client) ListActiveBanners(ctx context.Context, limit int) ([]view.Banner, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.ListActiveBanners(ctx, &catalogv1.ListActiveBannersRequest{Limit: int32(limit)})
	if err != nil {
		return nil, fmt.Errorf("cataloggrpc: active banners: %w", err)
	}
	out := make([]view.Banner, 0, len(resp.GetBanners()))
	for _, b := range resp.GetBanners() {
		out = append(out, bannerToView(b))
	}
	return out, nil
}

// TrackBannerClick counts one CTA click (S7).
func (c *Client) TrackBannerClick(ctx context.Context, bannerID string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.TrackBannerClick(ctx, &catalogv1.TrackBannerClickRequest{BannerId: bannerID})
	if err != nil {
		return 0, fmt.Errorf("cataloggrpc: banner click: %w", err)
	}
	return resp.GetClicks(), nil
}

// Boost activates paid promotion for one merchant card (S7).
func (c *Client) Boost(ctx context.Context, productID, merchantID string, days int) (view.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.BoostProduct(ctx, &catalogv1.BoostProductRequest{
		ProductId:  productID,
		MerchantId: merchantID,
		Days:       int32(days),
	})
	if err != nil {
		return view.Product{}, fmt.Errorf("cataloggrpc: boost: %w", err)
	}
	return toView(resp.GetProduct()), nil
}

func (c *Client) GetProduct(ctx context.Context, id string) (view.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.GetProduct(ctx, &catalogv1.GetProductRequest{Id: id})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return view.Product{}, view.ErrNotFound
		}
		return view.Product{}, fmt.Errorf("cataloggrpc: get: %w", err)
	}
	return toView(resp.GetProduct()), nil
}

// Similar returns the catalog's nearest-neighbour products (embedding
// distance); the anchor itself never comes back.
func (c *Client) Similar(ctx context.Context, id string, limit int) ([]view.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.GetSimilar(ctx, &catalogv1.GetSimilarRequest{Id: id, PageSize: int32(limit)})
	if err != nil {
		return nil, fmt.Errorf("cataloggrpc: similar: %w", err)
	}
	items := make([]view.Product, 0, len(resp.GetProducts()))
	for _, p := range resp.GetProducts() {
		items = append(items, toView(p))
	}
	return items, nil
}

func toView(p *catalogv1.Product) view.Product {
	if p == nil {
		return view.Product{}
	}
	m := p.GetPrice()
	attrs := make([]view.ProductAttribute, 0, len(p.GetAttributes()))
	for _, a := range p.GetAttributes() {
		attrs = append(attrs, view.ProductAttribute{
			Key:     a.GetKey(),
			Title:   a.GetTitle(),
			Display: a.GetValueDisplay(),
		})
	}
	return view.Product{
		ID:          p.GetId(),
		SKU:         p.GetSku(),
		Title:       p.GetTitle(),
		Description: p.GetDescription(),
		Brand:       p.GetBrand(),
		Category:    p.GetCategory(),
		Price:       view.Money{MinorUnits: m.GetMinorUnits(), Currency: m.GetCurrencyCode()},
		ImageURL:    p.GetImageUrl(),
		MerchantID:  p.GetMerchantId(),
		BoostUntil:  p.GetBoostUntil(),
		Attributes:  attrs,
	}
}

// GetBySkus implements viewcatalog.CatalogPort: one batched lookup; SKUs
// without a row are absent from the result.
func (c *Client) GetBySkus(ctx context.Context, skus []string) ([]view.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.GetProductsBySkus(ctx, &catalogv1.GetProductsBySkusRequest{Skus: skus})
	if err != nil {
		return nil, fmt.Errorf("cataloggrpc: get by skus: %w", err)
	}
	items := make([]view.Product, 0, len(resp.GetProducts()))
	for _, p := range resp.GetProducts() {
		items = append(items, toView(p))
	}
	return items, nil
}

// Search implements viewcatalog.CatalogPort: one hybrid faceted page.
func (c *Client) Search(ctx context.Context, q viewcatalog.SearchQuery) (viewcatalog.SearchPage, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req := &catalogv1.SearchProductsRequest{
		Query:      q.QueryText,
		CategoryId: q.CategoryID,
		Sort:       toProtoSort(q.Sort),
		PageSize:   int32(q.Limit),
		PageToken:  q.Cursor,
	}
	if q.Filters != nil {
		req.Filters = map[string]*catalogv1.AttributeValue{}
		for key, v := range q.Filters {
			req.Filters[key] = toProtoValue(v)
		}
	}

	resp, err := c.catalog.SearchProducts(ctx, req)
	if err != nil {
		if status.Code(err) == codes.InvalidArgument {
			return viewcatalog.SearchPage{}, fmt.Errorf("%w: %s", viewcatalog.ErrInvalidQuery, "search request rejected")
		}
		return viewcatalog.SearchPage{}, fmt.Errorf("cataloggrpc: search: %w", err)
	}

	items := make([]view.Product, 0, len(resp.GetProducts()))
	for _, p := range resp.GetProducts() {
		items = append(items, toView(p))
	}
	facets := make([]view.Facet, 0, len(resp.GetFacets()))
	for _, f := range resp.GetFacets() {
		values := make([]view.FacetValue, 0, len(f.GetValues()))
		for _, v := range f.GetValues() {
			values = append(values, view.FacetValue{
				Value: fromProtoValue(v.GetValue()),
				Label: v.GetLabel(),
				Count: int64(v.GetCount()),
			})
		}
		facets = append(facets, view.Facet{Key: f.GetKey(), Title: f.GetTitle(), Values: values})
	}
	return viewcatalog.SearchPage{
		Items:      items,
		Total:      resp.GetTotal(),
		Facets:     facets,
		NextCursor: resp.GetNextPageToken(),
	}, nil
}

func toProtoSort(sort string) catalogv1.Sort {
	switch sort {
	case "price_asc":
		return catalogv1.Sort_SORT_PRICE_ASC
	case "price_desc":
		return catalogv1.Sort_SORT_PRICE_DESC
	case "newest":
		return catalogv1.Sort_SORT_NEWEST
	default:
		return catalogv1.Sort_SORT_RELEVANCE
	}
}

func toProtoValue(v view.Value) *catalogv1.AttributeValue {
	switch v.Kind {
	case "number":
		return &catalogv1.AttributeValue{Value: &catalogv1.AttributeValue_NumberValue{NumberValue: v.Number}}
	case "bool":
		return &catalogv1.AttributeValue{Value: &catalogv1.AttributeValue_BoolValue{BoolValue: v.Bool}}
	default:
		return &catalogv1.AttributeValue{Value: &catalogv1.AttributeValue_StringValue{StringValue: v.String}}
	}
}

func fromProtoValue(v *catalogv1.AttributeValue) view.Value {
	switch v.GetValue().(type) {
	case *catalogv1.AttributeValue_NumberValue:
		return view.Value{Kind: "number", Number: v.GetNumberValue()}
	case *catalogv1.AttributeValue_BoolValue:
		return view.Value{Kind: "bool", Bool: v.GetBoolValue()}
	default:
		return view.Value{Kind: "string", String: v.GetStringValue()}
	}
}

var _ viewcatalog.CatalogPort = (*Client)(nil)

// Categories implements viewcatalog.CatalogPort: the whole category tree.
func (c *Client) Categories(ctx context.Context) ([]view.Category, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.ListCategories(ctx, &catalogv1.ListCategoriesRequest{})
	if err != nil {
		return nil, fmt.Errorf("cataloggrpc: categories: %w", err)
	}
	out := make([]view.Category, 0, len(resp.GetCategories()))
	for _, cat := range resp.GetCategories() {
		out = append(out, toViewCategory(cat))
	}
	return out, nil
}

func toViewCategory(c *catalogv1.Category) view.Category {
	if c == nil {
		return view.Category{}
	}
	children := make([]view.Category, 0, len(c.GetChildren()))
	for _, ch := range c.GetChildren() {
		children = append(children, toViewCategory(ch))
	}
	return view.Category{
		ID:       c.GetId(),
		ParentID: c.GetParentId(),
		Slug:     c.GetSlug(),
		Title:    c.GetTitle(),
		Children: children,
	}
}

// GetMerchantByUser resolves (and on first use claims) the merchant of a
// seller user — the seller cabinet identity.
func (c *Client) GetMerchantByUser(ctx context.Context, userID string) (view.Merchant, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.GetMerchantByUser(ctx, &catalogv1.GetMerchantByUserRequest{UserId: userID})
	if err != nil {
		return view.Merchant{}, fmt.Errorf("cataloggrpc: merchant by user: %w", err)
	}
	m := resp.GetMerchant()
	return view.Merchant{
		ID: m.GetId(), Slug: m.GetSlug(), Title: m.GetTitle(),
		Description: m.GetDescription(), Status: m.GetStatus(),
	}, nil
}

// CreateProduct inserts a merchant-owned card.
func (c *Client) CreateProduct(ctx context.Context, p view.Product) (view.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.CreateProduct(ctx, &catalogv1.CreateProductRequest{
		Sku:         p.SKU,
		Title:       p.Title,
		Description: p.Description,
		Brand:       p.Brand,
		Category:    p.Category,
		ImageUrl:    p.ImageURL,
		MerchantId:  p.MerchantID,
		Price: &catalogv1.Money{
			MinorUnits:   p.Price.MinorUnits,
			CurrencyCode: p.Price.Currency,
		},
	})
	if err != nil {
		return view.Product{}, fmt.Errorf("cataloggrpc: create product: %w", err)
	}
	return toView(resp.GetProduct()), nil
}

// UpdateProduct patches one merchant-owned card.
func (c *Client) UpdateProduct(ctx context.Context, p view.Product) (view.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.UpdateProduct(ctx, &catalogv1.UpdateProductRequest{
		Id:    p.ID,
		Title: p.Title,
		Description: p.Description,
		MerchantId:  p.MerchantID,
		Price: &catalogv1.Money{
			MinorUnits:   p.Price.MinorUnits,
			CurrencyCode: p.Price.Currency,
		},
	})
	if err != nil {
		return view.Product{}, fmt.Errorf("cataloggrpc: update product: %w", err)
	}
	return toView(resp.GetProduct()), nil
}

// ListByMerchant returns one page of the merchant's products.
func (c *Client) ListByMerchant(ctx context.Context, merchantID, cursor string, limit int) (viewcatalog.Page, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.ListMerchantProducts(ctx, &catalogv1.ListMerchantProductsRequest{
		MerchantId: merchantID,
		PageSize:   int32(limit),
		PageToken:  cursor,
	})
	if err != nil {
		return viewcatalog.Page{}, fmt.Errorf("cataloggrpc: merchant products: %w", err)
	}
	items := make([]view.Product, 0, len(resp.GetProducts()))
	for _, p := range resp.GetProducts() {
		items = append(items, toView(p))
	}
	return viewcatalog.Page{Items: items, NextCursor: resp.GetNextPageToken()}, nil
}
