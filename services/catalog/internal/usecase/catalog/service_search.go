package catalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
)

const (
	searchDefaultPageSize = 20
	searchMaxPageSize     = 50
)

// Categories returns the category tree for navigation and facet rendering.
func (s *Service) Categories(ctx context.Context) ([]taxonomy.Category, error) {
	ctx, done := obs.Span(ctx, "catalog.Categories")
	defer done()

	return s.repo.Categories(ctx)
}

// Search runs one hybrid search page. The use case clamps the page size and
// delegates filter validation plus ranking to the adapter — SQL-side
// validation against the effective attribute definitions is the single
// source of truth for what is filterable.
func (s *Service) Search(ctx context.Context, q SearchQuery) (SearchResult, error) {
	ctx, done := obs.Span(ctx, "catalog.Search")
	defer done()

	if q.Limit <= 0 {
		q.Limit = searchDefaultPageSize
	}
	if q.Limit > searchMaxPageSize {
		q.Limit = searchMaxPageSize
	}
	if q.Offset < 0 {
		return SearchResult{}, fmt.Errorf("%w: negative offset", ErrInvalidQuery)
	}
	for key, v := range q.Filters {
		if key == "" {
			return SearchResult{}, fmt.Errorf("%w: empty filter key", ErrInvalidQuery)
		}
		if v.Kind == "" {
			return SearchResult{}, fmt.Errorf("%w: filter %q has no value kind", ErrInvalidQuery, key)
		}
	}
	res, err := s.repo.Search(ctx, q)
	if err != nil {
		if errors.Is(err, ErrInvalidQuery) {
			return SearchResult{}, err
		}
		return SearchResult{}, err
	}
	return res, nil
}
