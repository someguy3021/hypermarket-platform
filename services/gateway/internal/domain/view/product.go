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
	MerchantID  string
	// BoostUntil is the paid-promotion horizon (S7, RFC 3339; empty when
	// the card is not boosted).
	BoostUntil  string
	// Attributes carries the product's display attributes with localized
	// titles and a storefront-ready value string; empty on list responses.
	Attributes []ProductAttribute
}

// ProductAttribute is one taxonomy attribute of a product ready for display.
type ProductAttribute struct {
	Key     string
	Title   string
	Display string
}

// ErrNotFound means the requested product does not exist upstream.
var ErrNotFound = errors.New("view: product not found")

// Merchant is a seller entity on the platform.
type Merchant struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
}
