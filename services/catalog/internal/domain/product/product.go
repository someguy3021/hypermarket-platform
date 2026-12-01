// Package product is the catalog domain: the Product aggregate and its
// invariants. The domain imports nothing outside the standard library —
// application and adapter layers depend on it, never the other way around.
package product

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Money is a value object: an amount in minor units (kopecks for RUB) plus
// an ISO 4217 currency code. Money is never a float.
type Money struct {
	MinorUnits int64
	Currency   string
}

// Product is the catalog aggregate root.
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

var (
	// ErrNotFound means no product matches the identifier.
	ErrNotFound = errors.New("product: not found")
	// ErrInvalid means an invariant was violated during construction.
	ErrInvalid = errors.New("product: invalid")
)

// New builds a Product and enforces invariants. Invalid input returns
// ErrInvalid — never a silently broken entity.
func New(id, sku, title, description, brand, category string, price Money, imageURL string) (Product, error) {
	p := Product{
		ID:          strings.TrimSpace(id),
		SKU:         strings.TrimSpace(sku),
		Title:       strings.TrimSpace(title),
		Description: strings.TrimSpace(description),
		Brand:       strings.TrimSpace(brand),
		Category:    strings.TrimSpace(category),
		Price:       price,
		ImageURL:    strings.TrimSpace(imageURL),
	}
	if err := p.validate(); err != nil {
		return Product{}, err
	}
	return p, nil
}

func (p Product) validate() error {
	switch {
	case p.ID == "":
		return fmt.Errorf("%w: id is required", ErrInvalid)
	case p.SKU == "":
		return fmt.Errorf("%w: sku is required", ErrInvalid)
	case len(p.SKU) > 64:
		return fmt.Errorf("%w: sku longer than 64 bytes", ErrInvalid)
	case utf8.RuneCountInString(p.Title) == 0:
		return fmt.Errorf("%w: title is required", ErrInvalid)
	case utf8.RuneCountInString(p.Title) > 300:
		return fmt.Errorf("%w: title longer than 300 runes", ErrInvalid)
	case utf8.RuneCountInString(p.Description) > 5000:
		return fmt.Errorf("%w: description longer than 5000 runes", ErrInvalid)
	case utf8.RuneCountInString(p.Brand) > 100:
		return fmt.Errorf("%w: brand longer than 100 runes", ErrInvalid)
	case p.Category == "":
		return fmt.Errorf("%w: category is required", ErrInvalid)
	case p.Price.MinorUnits < 0:
		return fmt.Errorf("%w: price cannot be negative", ErrInvalid)
	case !isValidCurrency(p.Price.Currency):
		return fmt.Errorf("%w: currency must be a 3-letter ISO 4217 code", ErrInvalid)
	default:
		return nil
	}
}

func isValidCurrency(c string) bool {
	if len(c) != 3 {
		return false
	}
	for _, r := range c {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
