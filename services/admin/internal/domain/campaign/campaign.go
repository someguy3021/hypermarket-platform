// Package campaign is the admin-owned campaigns domain. Stdlib-only.
package campaign

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Campaign is a percent discount applied to a set of SKUs inside a window.
type Campaign struct {
	ID              string
	Name            string
	DiscountPercent int32
	SKUs            []string
	Active          bool
	StartsAt        *time.Time // nil = open
	EndsAt          *time.Time // nil = open
	CreatedAt       time.Time
}

var (
	// ErrNotFound means no campaign matches the id.
	ErrNotFound = errors.New("campaign: not found")
	// ErrInvalid signals malformed campaign input.
	ErrInvalid = errors.New("campaign: invalid")
)

// Validate enforces shape rules for a new campaign.
func Validate(name string, discountPercent int32, skus []string, startsAt, endsAt *time.Time) error {
	switch {
	case utf8.RuneCountInString(strings.TrimSpace(name)) == 0:
		return fmt.Errorf("%w: name is required", ErrInvalid)
	case utf8.RuneCountInString(name) > 100:
		return fmt.Errorf("%w: name longer than 100 runes", ErrInvalid)
	case discountPercent < 1 || discountPercent > 99:
		return fmt.Errorf("%w: discount_percent must be 1..99", ErrInvalid)
	case len(skus) == 0:
		return fmt.Errorf("%w: at least one sku is required", ErrInvalid)
	case hasEmptySku(skus):
		return fmt.Errorf("%w: empty sku in list", ErrInvalid)
	case startsAt != nil && endsAt != nil && endsAt.Before(*startsAt):
		return fmt.Errorf("%w: ends_at before starts_at", ErrInvalid)
	default:
		return nil
	}
}

// IsActiveNow reports whether the campaign window covers t.
func (c Campaign) IsActiveNow(t time.Time) bool {
	if !c.Active {
		return false
	}
	if c.StartsAt != nil && t.Before(*c.StartsAt) {
		return false
	}
	if c.EndsAt != nil && t.After(*c.EndsAt) {
		return false
	}
	return true
}

// DiscountedPrice applies the percent to a base minor-unit price
// (round half up — a shop rounds in the customer's favour at .5 kopecks).
func (c Campaign) DiscountedPrice(baseMinor int64) int64 {
	discount := baseMinor * int64(c.DiscountPercent) / 100
	remainder := baseMinor * int64(c.DiscountPercent) % 100
	if remainder >= 50 {
		discount++
	}
	return baseMinor - discount
}

func hasEmptySku(skus []string) bool {
	for _, s := range skus {
		if strings.TrimSpace(s) == "" {
			return true
		}
	}
	return false
}
