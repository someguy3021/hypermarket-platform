package viewcatalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

const (
	defaultPageSize = 20
	maxPageSize     = 50
)

// Service orchestrates storefront use cases.
type Service struct {
	catalog CatalogPort
	log     *slog.Logger
}

func NewService(catalog CatalogPort, log *slog.Logger) *Service {
	return &Service{catalog: catalog, log: log}
}

// List returns a storefront page. Any catalog failure degrades the response
// instead of failing the request: the storefront stays alive (HTTP 200 with
// degraded=true), and the caller decides how to render the fallback.
// CreateBanner stores one self-serve promo banner (S7).
func (s *Service) CreateBanner(ctx context.Context, b Banner) (Banner, error) {
	return s.catalog.CreateBanner(ctx, b)
}

// MerchantBanners lists the seller's slots with stats (S7).
func (s *Service) MerchantBanners(ctx context.Context, merchantID string) ([]Banner, error) {
	return s.catalog.ListMerchantBanners(ctx, merchantID)
}

// ActiveBanners serves the carousel feed (S7; one impression per serve).
func (s *Service) ActiveBanners(ctx context.Context, limit int) ([]Banner, error) {
	return s.catalog.ListActiveBanners(ctx, limit)
}

// TrackBannerClick counts one CTA click (S7).
func (s *Service) TrackBannerClick(ctx context.Context, bannerID string) (int64, error) {
	return s.catalog.TrackBannerClick(ctx, bannerID)
}

// Boost activates paid promotion for one merchant card (S7).
func (s *Service) Boost(ctx context.Context, productID, merchantID string, days int) (view.Product, error) {
	return s.catalog.Boost(ctx, productID, merchantID, days)
}

func (s *Service) List(ctx context.Context, q Query) (Page, error) {
	ctx, done := obs.Span(ctx, "viewcatalog.List")
	defer done()

	if q.Limit <= 0 {
		q.Limit = defaultPageSize
	}
	if q.Limit > maxPageSize {
		q.Limit = maxPageSize
	}

	page, err := s.catalog.ListProducts(ctx, q)
	if err != nil {
		if errors.Is(err, ErrInvalidQuery) {
			return Page{}, err
		}
		s.log.WarnContext(ctx, "catalog degraded", "error", err)
		return Page{Degraded: true}, nil
	}
	return page, nil
}

// Get returns one product. Unlike List there is no meaningful fallback for a
// single missing card, so upstream errors surface to the transport layer.
func (s *Service) Get(ctx context.Context, id string) (view.Product, error) {
	ctx, done := obs.Span(ctx, "viewcatalog.Get")
	defer done()

	if id == "" {
		return view.Product{}, fmt.Errorf("%w: id is required", ErrInvalidQuery)
	}
	p, err := s.catalog.GetProduct(ctx, id)
	if err != nil {
		if errors.Is(err, ErrInvalidQuery) {
			return view.Product{}, err
		}
		s.log.WarnContext(ctx, "catalog get failed", "error", err)
	}
	return p, err
}

// Similar returns the "similar products" block for a product card.
// Degradation contract mirrors List: catalog trouble yields an empty block,
// never a failed product page.
func (s *Service) Similar(ctx context.Context, id string, limit int) ([]view.Product, error) {
	ctx, done := obs.Span(ctx, "viewcatalog.Similar")
	defer done()

	if id == "" {
		return []view.Product{}, nil
	}
	if limit <= 0 || limit > 10 {
		limit = 5
	}
	items, err := s.catalog.Similar(ctx, id, limit)
	if err != nil {
		s.log.WarnContext(ctx, "catalog similar failed", "error", err)
		return []view.Product{}, nil
	}
	return items, nil
}

// GetBySkus batch-resolves products for co-purchase blocks; degrades empty.
func (s *Service) GetBySkus(ctx context.Context, skus []string) ([]view.Product, error) {
	ctx, done := obs.Span(ctx, "viewcatalog.GetBySkus")
	defer done()

	if len(skus) == 0 {
		return []view.Product{}, nil
	}
	items, err := s.catalog.GetBySkus(ctx, skus)
	if err != nil {
		s.log.WarnContext(ctx, "catalog get-by-skus failed", "error", err)
		return []view.Product{}, nil
	}
	return items, nil
}

// Search runs one hybrid faceted search page with List's degradation
// contract: catalog trouble degrades the page instead of failing the
// request.
func (s *Service) Search(ctx context.Context, q SearchQuery) (SearchPage, error) {
	ctx, done := obs.Span(ctx, "viewcatalog.Search")
	defer done()

	if q.Limit <= 0 {
		q.Limit = defaultPageSize
	}
	if q.Limit > maxPageSize {
		q.Limit = maxPageSize
	}
	switch q.Sort {
	case "", "relevance", "price_asc", "price_desc", "newest":
	default:
		return SearchPage{}, fmt.Errorf("%w: unknown sort %q", ErrInvalidQuery, q.Sort)
	}

	page, err := s.catalog.Search(ctx, q)
	if err != nil {
		if errors.Is(err, ErrInvalidQuery) {
			return SearchPage{}, err
		}
		s.log.WarnContext(ctx, "catalog search degraded", "error", err)
		return SearchPage{Degraded: true}, nil
	}
	return page, nil
}

// Categories exposes the catalog's category tree for the storefront
// sidebar and the search empty-state hints.
func (s *Service) Categories(ctx context.Context) ([]view.Category, error) {
	ctx, done := obs.Span(ctx, "viewcatalog.Categories")
	defer done()

	return s.catalog.Categories(ctx)
}

// GetMyMerchant resolves the seller cabinet identity; degrades to a stub.
func (s *Service) GetMyMerchant(ctx context.Context, userID string) (view.Merchant, error) {
	if userID == "" {
		return view.Merchant{}, fmt.Errorf("%w: user id is required", ErrInvalidQuery)
	}
	m, err := s.catalog.GetMerchantByUser(ctx, userID)
	if err != nil {
		return view.Merchant{}, err
	}
	return m, nil
}

// CreateProduct inserts a merchant-owned card; the gateway resolves the
// merchant from the seller identity before calling.
func (s *Service) CreateProduct(ctx context.Context, p view.Product) (view.Product, error) {
	if p.SKU == "" || p.Title == "" {
		return view.Product{}, fmt.Errorf("%w: sku and title are required", ErrInvalidQuery)
	}
	out, err := s.catalog.CreateProduct(ctx, p)
	if err != nil {
		return view.Product{}, err
	}
	return out, nil
}

// UpdateProduct patches one merchant-owned card.
func (s *Service) UpdateProduct(ctx context.Context, p view.Product) (view.Product, error) {
	return s.catalog.UpdateProduct(ctx, p)
}

// ListByMerchant returns one page of the merchant's products.
func (s *Service) ListByMerchant(ctx context.Context, merchantID, cursor string, limit int) (Page, error) {
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	return s.catalog.ListByMerchant(ctx, merchantID, cursor, limit)
}
