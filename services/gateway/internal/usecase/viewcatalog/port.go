// Package viewcatalog is the gateway's application layer: building storefront
// views over downstream services. The CatalogPort abstracts the catalog
// service; degradation policy lives here, so the storefront survives a
// catalog outage (blueprint DoD: "catalog down → storefront still alive").
package viewcatalog

import (
	"context"
	"errors"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

// ErrInvalidQuery signals a malformed storefront query.
var ErrInvalidQuery = errors.New("viewcatalog: invalid query")

// Query is a storefront page request. Cursor is opaque.
type Query struct {
	Category string
	Cursor   string
	Limit    int
	// BoostFirst leads the feed with promoted cards (S7).
	BoostFirst bool
}

// Banner aliases the storefront banner view (S7).
type Banner = view.Banner

// Page is a storefront page. Degraded=true means downstream data was not
// available at request time and the client should show a fallback banner.
type Page struct {
	Items      []view.Product
	NextCursor string
	Degraded   bool
}

// SearchQuery is a storefront hybrid-search request (stage E4).
type SearchQuery struct {
	QueryText  string
	CategoryID string
	// Sort is "", "price_asc", "price_desc" or "newest"; empty = relevance
	// for text queries, newest otherwise.
	Sort    string
	Filters map[string]view.Value
	Cursor  string
	Limit   int
}

// SearchPage is one search result page with the whole scope's facets.
type SearchPage struct {
	Items      []view.Product
	Total      int64
	Facets     []view.Facet
	NextCursor string
	Degraded   bool
}

// CatalogPort is the driven port for the catalog service.
type CatalogPort interface {
	ListProducts(ctx context.Context, q Query) (Page, error)
	// Boost activates paid promotion for one merchant card (S7).
	Boost(ctx context.Context, productID, merchantID string, days int) (view.Product, error)
	// Self-serve promo banners (S7).
	CreateBanner(ctx context.Context, b Banner) (Banner, error)
	ListMerchantBanners(ctx context.Context, merchantID string) ([]Banner, error)
	ListActiveBanners(ctx context.Context, limit int) ([]Banner, error)
	TrackBannerClick(ctx context.Context, bannerID string) (int64, error)
	GetProduct(ctx context.Context, id string) (view.Product, error)
	// Similar returns nearest-neighbour products by embedding distance.
	Similar(ctx context.Context, id string, limit int) ([]view.Product, error)
	// GetBySkus batch-resolves products by SKU; missing SKUs are absent.
	GetBySkus(ctx context.Context, skus []string) ([]view.Product, error)
	// GetMerchantByUser resolves (and claims) the seller's merchant.
	GetMerchantByUser(ctx context.Context, userID string) (view.Merchant, error)
	// Seller product writes (cabinet S3).
	CreateProduct(ctx context.Context, p view.Product) (view.Product, error)
	UpdateProduct(ctx context.Context, p view.Product) (view.Product, error)
	ListByMerchant(ctx context.Context, merchantID, cursor string, limit int) (Page, error)
	// Search runs one hybrid faceted search page.
	Search(ctx context.Context, q SearchQuery) (SearchPage, error)
	// Categories returns the whole category tree (roots nested).
	Categories(ctx context.Context) ([]view.Category, error)
}
