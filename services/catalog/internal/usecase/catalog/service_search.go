package catalog

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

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

	key := cacheSearchKey(q)
	if res, ok := s.cache.GetSearch(ctx, key); ok {
		return res, nil
	}

	v, err, _ := s.sf.Do(key, func() (any, error) {
		defer obs.CacheFetch()()
		res, err := s.repo.Search(context.WithoutCancel(ctx), q)
		if err != nil {
			return nil, err
		}
		s.cache.PutSearch(ctx, key, res)
		return res, nil
	})
	if err != nil {
		if errors.Is(err, ErrInvalidQuery) {
			return SearchResult{}, err
		}
		return SearchResult{}, err
	}
	return v.(SearchResult), nil
}

// cacheSearchKey canonicalizes a search query into the cache key. The
// filter map is rendered in sorted key order so two identical queries with
// different Go map iteration orders collapse onto one entry.
func cacheSearchKey(q SearchQuery) string {
	var b strings.Builder
	b.WriteString("search|")
	b.WriteString(q.Query)
	b.WriteString("|")
	b.WriteString(q.CategoryID)
	b.WriteString("|")
	b.WriteString(strconv.Itoa(q.Offset))
	b.WriteString("|")
	b.WriteString(strconv.Itoa(q.Limit))
	b.WriteString("|")
	b.WriteString(strconv.Itoa(int(q.Sort)))
	if q.PriceMin != nil {
		b.WriteString("|pmin=")
		b.WriteString(strconv.FormatInt(q.PriceMin.MinorUnits, 10))
		b.WriteString(":")
		b.WriteString(q.PriceMin.Currency)
	}
	if q.PriceMax != nil {
		b.WriteString("|pmax=")
		b.WriteString(strconv.FormatInt(q.PriceMax.MinorUnits, 10))
		b.WriteString(":")
		b.WriteString(q.PriceMax.Currency)
	}
	keys := make([]string, 0, len(q.Filters))
	for k := range q.Filters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		f := q.Filters[k]
		b.WriteString("|f:")
		b.WriteString(k)
		b.WriteString("=")
		b.WriteString(string(f.Kind))
		b.WriteString(":")
		b.WriteString(f.String)
		b.WriteString(":")
		b.WriteString(strconv.FormatFloat(f.Number, 'g', -1, 64))
		b.WriteString(":")
		b.WriteString(strconv.FormatBool(f.Bool))
	}
	return b.String()
}
