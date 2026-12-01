// Package view is the gateway's storefront domain: what the BFF shows to
// the web client. It is intentionally decoupled from the catalog service's
// domain — services exchange only proto contracts, never domain types.
package view

import "errors"

// Money is the storefront representation of a price (minor units + code).
type Money struct {
	MinorUnits int64
	Currency   string
}

// Product is a catalog item as displayed on the storefront.
type Product struct {
	ID          string
	SKU         string
	Title       string
	Description string
	Brand       string
	Category    string
	Price       Money
	ImageURL    string
}

// ErrNotFound means the requested product does not exist upstream.
var ErrNotFound = errors.New("view: product not found")
