package catalog

import (
	"context"
	"fmt"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
)

const (
	defaultPageSize = 20
	maxPageSize     = 50
)

// Service orchestrates catalog use cases.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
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
	return s.repo.List(ctx, q)
}

// Get returns a single product by id.
func (s *Service) Get(ctx context.Context, id string) (product.Product, error) {
	ctx, done := obs.Span(ctx, "catalog.Get")
	defer done()

	if id == "" {
		return product.Product{}, fmt.Errorf("%w: id is required", ErrInvalidQuery)
	}
	return s.repo.Get(ctx, id)
}
