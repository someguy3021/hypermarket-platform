// Package catalog is the application layer of the catalog service: use cases
// over products, expressed against the Repository port. Persistence details
// live in adapters; this package knows nothing about Postgres or gRPC.
package catalog

import (
	"context"
	"errors"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
)

// ErrInvalidQuery signals a malformed query (bad cursor, empty id). Transport
// adapters map it to their own "invalid argument" semantics.
var ErrInvalidQuery = errors.New("catalog: invalid query")

// ListQuery is an opaque page query. The cursor is an opaque token produced
// by the repository — the use case never inspects its format.
type ListQuery struct {
	Category string
	Cursor   string
	Limit    int
	// MerchantID scopes the listing to one seller (cabinet).
	MerchantID string
	// BoostFirst leads the feed with actively promoted cards (S7).
	BoostFirst bool
}

// Page is one slice of the product listing.
type Page struct {
	Items      []product.Product
	NextCursor string // empty when there are no more pages
}

// Repository is the driven port the use case depends on.
type Repository interface {
	List(ctx context.Context, q ListQuery) (Page, error)
	Get(ctx context.Context, id string) (product.Product, error)
	// GetBySkus returns only the products whose SKU is in the list;
	// missing SKUs are simply absent from the result.
	GetBySkus(ctx context.Context, skus []string) ([]product.Product, error)
	// Categories returns the category tree (roots with children nested).
	Categories(ctx context.Context) ([]taxonomy.Category, error)
	// Search runs one hybrid (lexical + semantic) faceted search.
	Search(ctx context.Context, q SearchQuery) (SearchResult, error)
	// Similar returns the nearest products to the anchor id by the cosine
	// distance between stored embeddings; products without an embedding
	// (and the anchor itself) are absent from the result.
	Similar(ctx context.Context, id string, limit int) ([]product.Product, error)
	// GetMerchantByUser resolves (and on first use claims) the merchant of
	// a seller user — the seller cabinet identity (taxonomy.Merchant).
	GetMerchantByUser(ctx context.Context, userID string) (taxonomy.Merchant, error)
	// Create inserts a merchant-owned product.
	Create(ctx context.Context, p product.Product) (product.Product, error)
	// Update patches mutable fields, ownership-scoped by merchant_id.
	Update(ctx context.Context, p product.Product) (product.Product, error)
	// Boost activates paid promotion for one merchant card (S7),
	// ownership-scoped; returns the fresh card.
	Boost(ctx context.Context, productID, merchantID string, days int) (product.Product, error)
	// Self-serve promo banners (S7): create, own listing with stats,
	// active carousel feed (counts one impression per serve) and the
	// public click tracker.
	CreateBanner(ctx context.Context, b taxonomy.PromoBanner) (taxonomy.PromoBanner, error)
	ListMerchantBanners(ctx context.Context, merchantID string) ([]taxonomy.PromoBanner, error)
	ListActiveBanners(ctx context.Context, limit int) ([]taxonomy.PromoBanner, error)
	TrackBannerClick(ctx context.Context, bannerID string) (int64, error)
}
