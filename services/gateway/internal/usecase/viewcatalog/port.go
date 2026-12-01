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
}

// Page is a storefront page. Degraded=true means downstream data was not
// available at request time and the client should show a fallback banner.
type Page struct {
	Items      []view.Product
	NextCursor string
	Degraded   bool
}

// CatalogPort is the driven port for the catalog service.
type CatalogPort interface {
	ListProducts(ctx context.Context, q Query) (Page, error)
	GetProduct(ctx context.Context, id string) (view.Product, error)
}
