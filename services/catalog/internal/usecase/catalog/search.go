package catalog

import (
	"context"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
)

// Sort orders search results; zero value = relevance when the query has
// text, newest otherwise (resolved by the adapter).
type Sort int

const (
	SortRelevance Sort = iota
	SortPriceAsc
	SortPriceDesc
	SortNewest
)

// SearchQuery is one hybrid-search request. Filters are already typed; the
// adapter validates their keys against the category's effective definitions
// (unknown or non-filterable keys are rejected as invalid queries).
type SearchQuery struct {
	Query      string
	CategoryID string
	Filters    map[string]taxonomy.AttributeValue
	PriceMin   *product.Money
	PriceMax   *product.Money
	Sort       Sort
	// Offset is decoded from the opaque page token by the transport layer;
	// the adapter translates it into SQL OFFSET.
	Offset int
	Limit  int
}

// FacetValue is one aggregation bucket of a filterable attribute.
type FacetValue struct {
	Value taxonomy.AttributeValue
	Label string
	Count int64
}

// Facet is one filterable attribute aggregated over the search scope.
type Facet struct {
	Key    string
	Title  string
	Values []FacetValue
}

// SearchResult is one page of search output plus the whole scope's facets.
type SearchResult struct {
	Items      []product.Product
	Facets     []Facet
	Total      int64
	NextCursor string // empty when there are no more pages
}

// Search cursor codec: base64("v1|<offset>"). Offset pagination is used for
// ranked search (the score order is stable on a static catalog, and facets
// need an exact total anyway); plain listings keep the (created_at, id)
// keyset — the two cursors are not interchangeable. Transport adapters call
// Decode before handing the query over.
func EncodeSearchOffset(offset int) string {
	return base64.StdEncoding.EncodeToString([]byte("v1|" + strconv.Itoa(offset)))
}

func DecodeSearchOffset(token string) (int, error) {
	if token == "" {
		return 0, nil
	}
	raw, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return 0, ErrInvalidQuery
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 || parts[0] != "v1" {
		return 0, fmt.Errorf("%w: malformed search cursor", ErrInvalidQuery)
	}
	offset, err := strconv.Atoi(parts[1])
	if err != nil || offset < 0 {
		return 0, fmt.Errorf("%w: malformed search cursor", ErrInvalidQuery)
	}
	return offset, nil
}

// Embedder is the driven port that turns text into an embedding vector
// (backed by the inference gateway's OpenAI-compatible /v1/embeddings).
type Embedder interface {
	// Embed returns one vector per input text, in input order.
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// EmbeddingSink is the driven port for the embedding backfill loop.
type EmbeddingSink interface {
	// ProductsWithoutEmbedding returns up to limit products that still lack
	// a stored embedding vector, oldest first.
	ProductsWithoutEmbedding(ctx context.Context, limit int) ([]product.Product, error)
	// SaveEmbedding stores one vector for one product id.
	SaveEmbedding(ctx context.Context, productID string, vector []float32) error
}
