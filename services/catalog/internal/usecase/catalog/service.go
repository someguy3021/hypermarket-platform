package catalog

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
	"golang.org/x/sync/singleflight"
)

const (
	defaultPageSize = 20
	maxPageSize     = 50
)

// Service orchestrates catalog use cases.
type Service struct {
	repo  Repository
	cache ProductCache
	// changes publishes product-change events after writes (nil = off:
	// noChanges keeps the hot path branch-free). Every replica subscribes
	// to the same topic and invalidates its caches on foreign changes.
	changes ChangePublisher
	// sf collapses concurrent identical reads into one origin fetch — the
	// cache-stampede guard: N arrivals on a cold key cost one repo call.
	sf singleflight.Group
}

// NewService wires the use case. A nil cache means caching is off (the
// noCache stand-in keeps the hot path branch-free); extra changePublisher
// args beyond the first are ignored.
func NewService(repo Repository, cache ProductCache, changes ...ChangePublisher) *Service {
	if cache == nil {
		cache = noCache{}
	}
	ch := ChangePublisher(noChanges{})
	if len(changes) > 0 && changes[0] != nil {
		ch = changes[0]
	}
	return &Service{repo: repo, cache: cache, changes: ch}
}

// List returns one page of products. Page size is clamped so a caller cannot
// pressure the database with oversized requests.
func (s *Service) List(ctx context.Context, q ListQuery) (Page, error) {
	ctx, done := obs.Span(ctx, "catalog.List")
	defer done()

	if q.Limit <= 0 {
		q.Limit = defaultPageSize
	}
	if q.Limit > maxPageSize {
		q.Limit = maxPageSize
	}

	key := cachePageKey(q)
	if page, ok := s.cache.GetPage(ctx, key); ok {
		return page, nil
	}

	v, err, _ := s.sf.Do(key, func() (any, error) {
		defer obs.CacheFetch()()
		page, err := s.repo.List(ctx, q)
		if err != nil {
			return nil, err
		}
		s.cache.PutPage(ctx, key, page)
		return page, nil
	})
	if err != nil {
		return Page{}, err
	}
	return v.(Page), nil
}

const (
	defaultSimilarLimit = 5
	maxSimilarLimit     = 10
)

// CreateProduct inserts a merchant-owned card (seller cabinet S3).
// BoostProduct activates paid promotion for one merchant card (S7):
// 1..30 days, ownership scoped by the merchant.
func (s *Service) BoostProduct(ctx context.Context, productID, merchantID string, days int) (product.Product, error) {
	ctx, done := obs.Span(ctx, "catalog.BoostProduct")
	defer done()

	if productID == "" || merchantID == "" {
		return product.Product{}, fmt.Errorf("%w: product and merchant are required", ErrInvalidQuery)
	}
	if days <= 0 {
		days = 7
	}
	if days > 30 {
		days = 30
	}
	p, err := s.repo.Boost(ctx, productID, merchantID, days)
	if err != nil {
		return product.Product{}, err
	}
	s.invalidateProduct(ctx, p)
	return p, nil
}

// CreateBanner validates and stores one self-serve promo banner (S7).
func (s *Service) CreateBanner(ctx context.Context, b taxonomy.PromoBanner) (taxonomy.PromoBanner, error) {
	ctx, done := obs.Span(ctx, "catalog.CreateBanner")
	defer done()

	if b.MerchantID == "" || b.Title == "" {
		return taxonomy.PromoBanner{}, fmt.Errorf("%w: merchant and title are required", ErrInvalidQuery)
	}
	return s.repo.CreateBanner(ctx, b)
}

// ListMerchantBanners returns the seller's slots with stats (S7).
func (s *Service) ListMerchantBanners(ctx context.Context, merchantID string) ([]taxonomy.PromoBanner, error) {
	ctx, done := obs.Span(ctx, "catalog.ListMerchantBanners")
	defer done()

	return s.repo.ListMerchantBanners(ctx, merchantID)
}

// ListActiveBanners serves the storefront carousel feed (S7); the serve
// counts one impression per banner. Default 5, max 10.
func (s *Service) ListActiveBanners(ctx context.Context, limit int) ([]taxonomy.PromoBanner, error) {
	ctx, done := obs.Span(ctx, "catalog.ListActiveBanners")
	defer done()

	if limit <= 0 {
		limit = 5
	}
	if limit > 10 {
		limit = 10
	}
	return s.repo.ListActiveBanners(ctx, limit)
}

// TrackBannerClick counts one CTA click (S7).
func (s *Service) TrackBannerClick(ctx context.Context, bannerID string) (int64, error) {
	ctx, done := obs.Span(ctx, "catalog.TrackBannerClick")
	defer done()

	return s.repo.TrackBannerClick(ctx, bannerID)
}

func (s *Service) CreateProduct(ctx context.Context, p product.Product) (product.Product, error) {
	ctx, done := obs.Span(ctx, "catalog.CreateProduct")
	defer done()

	if p.SKU == "" || p.Title == "" {
		return product.Product{}, fmt.Errorf("%w: sku and title are required", ErrInvalidQuery)
	}
	p, err := s.repo.Create(ctx, p)
	if err != nil {
		return product.Product{}, err
	}
	s.invalidateProduct(ctx, p)
	return p, nil
}

// UpdateProduct patches one merchant-owned card; the WHERE clause carries
// merchant_id, so a seller cannot touch someone else's card.
func (s *Service) UpdateProduct(ctx context.Context, p product.Product) (product.Product, error) {
	ctx, done := obs.Span(ctx, "catalog.UpdateProduct")
	defer done()

	if p.ID == "" || p.MerchantID == "" {
		return product.Product{}, fmt.Errorf("%w: id and merchant are required", ErrInvalidQuery)
	}
	p, err := s.repo.Update(ctx, p)
	if err != nil {
		return product.Product{}, err
	}
	s.invalidateProduct(ctx, p)
	return p, nil
}

// SellerProducts returns one page of the merchant's own products.
func (s *Service) SellerProducts(ctx context.Context, q ListQuery) (Page, error) {
	ctx, done := obs.Span(ctx, "catalog.SellerProducts")
	defer done()

	if q.MerchantID == "" {
		return Page{}, fmt.Errorf("%w: merchant id is required", ErrInvalidQuery)
	}
	if q.Limit <= 0 {
		q.Limit = defaultPageSize
	}
	if q.Limit > maxPageSize {
		q.Limit = maxPageSize
	}
	return s.repo.List(ctx, q)
}

// GetMyMerchant resolves the seller cabinet identity for a platform user.
func (s *Service) GetMyMerchant(ctx context.Context, userID string) (taxonomy.Merchant, error) {
	ctx, done := obs.Span(ctx, "catalog.GetMyMerchant")
	defer done()

	if userID == "" {
		return taxonomy.Merchant{}, fmt.Errorf("%w: user id is required", ErrInvalidQuery)
	}
	return s.repo.GetMerchantByUser(ctx, userID)
}

// Similar returns products closest to the anchor by the embedding cosine
// distance — the storefront "similar products" block.
func (s *Service) Similar(ctx context.Context, id string, limit int) ([]product.Product, error) {
	ctx, done := obs.Span(ctx, "catalog.Similar")
	defer done()

	if id == "" {
		return nil, fmt.Errorf("%w: id is required", ErrInvalidQuery)
	}
	if limit <= 0 {
		limit = defaultSimilarLimit
	}
	if limit > maxSimilarLimit {
		limit = maxSimilarLimit
	}
	return s.repo.Similar(ctx, id, limit)
}

// Get returns a single product by id.
func (s *Service) Get(ctx context.Context, id string) (product.Product, error) {
	ctx, done := obs.Span(ctx, "catalog.Get")
	defer done()

	if id == "" {
		return product.Product{}, fmt.Errorf("%w: id is required", ErrInvalidQuery)
	}

	if p, ok := s.cache.GetProduct(ctx, id); ok {
		return p, nil
	}

	v, err, _ := s.sf.Do("p|"+id, func() (any, error) {
		defer obs.CacheFetch()()
		// The first caller's request may cancel mid-flight; the co-waiters
		// still want the card, so the origin fetch runs detached from the
		// client's cancellation.
		p, err := s.repo.Get(context.WithoutCancel(ctx), id)
		if err != nil {
			return nil, err
		}
		s.cache.PutProduct(ctx, p)
		return p, nil
	})
	if err != nil {
		return product.Product{}, err
	}
	return v.(product.Product), nil
}

// GetBySkus returns price snapshots for the requested SKUs — the checkout
// saga's batch lookup. Missing SKUs are absent from the result (the caller
// treats them as invalid items); an empty query is invalid.
//
// Deliberately NOT cached: the saga prices real money against these rows,
// so the checkout path reads the origin every time. The cache serves the
// storefront hot path only.
func (s *Service) GetBySkus(ctx context.Context, skus []string) ([]product.Product, error) {
	ctx, done := obs.Span(ctx, "catalog.GetBySkus")
	defer done()

	if len(skus) == 0 {
		return nil, fmt.Errorf("%w: skus is required", ErrInvalidQuery)
	}
	return s.repo.GetBySkus(ctx, skus)
}

// invalidateProduct drops the affected card and every listing/search page:
// a price, stock note or boost can reorder any feed, and per-key tracking
// would cost more than the coarse reset. Writes are rare; reads pay once.
// The change event tells other replicas (and the shared L2 consumer) to do
// the same; a lost event only delays their invalidation by one TTL.
func (s *Service) invalidateProduct(ctx context.Context, p product.Product) {
	s.cache.DropProduct(ctx, p.ID)
	s.cache.DropPages(ctx)
	s.changes.ProductChanged(ctx, p.ID, p.SKU)
}

// HandleProductChanged applies a foreign product-change event: drop the
// card and every cached feed. Idempotent — duplicate events are cheap.
func (s *Service) HandleProductChanged(ctx context.Context, productID string) {
	if productID == "" {
		return
	}
	s.cache.DropProduct(ctx, productID)
	s.cache.DropPages(ctx)
}

// cachePageKey canonicalizes a listing query into the cache key. All fields
// participate: omitting any would alias distinct pages onto one entry.
func cachePageKey(q ListQuery) string {
	return strings.Join([]string{
		"list",
		q.Category,
		q.Cursor,
		strconv.Itoa(q.Limit),
		q.MerchantID,
		strconv.FormatBool(q.BoostFirst),
	}, "|")
}
