// Package review is the reviews domain: entries and ratings. Stdlib-only.
package review

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Review is one customer review.
type Review struct {
	ID        string
	SKU       string
	Author    string
	Rating    int32
	Text      string
	CreatedAt string // RFC 3339
	// Phase E: identity-bound author (empty for guests) and the number of
	// "helpful" votes cast on this review.
	UserID       string
	HelpfulCount int64
	// Seller reply (S5): text + RFC3339 stamp, empty when not replied.
	ReplyText string
	RepliedAt string
}

// Rating is the incremental aggregate for one SKU.
type Rating struct {
	SKU     string
	Average float64 // 0 when count == 0
	Count   int32
}

var (
	// ErrNotFound means nothing matched.
	ErrNotFound = errors.New("review: not found")
	// ErrInvalid signals malformed review input.
	ErrInvalid = errors.New("review: invalid")
)

const (
	minRating = 1
	maxRating = 5
)

// Validate enforces review shape rules.
func Validate(sku, author string, rating int32, text string) error {
	switch {
	case strings.TrimSpace(sku) == "":
		return fmt.Errorf("%w: sku is required", ErrInvalid)
	case utf8.RuneCountInString(strings.TrimSpace(author)) == 0:
		return fmt.Errorf("%w: author is required", ErrInvalid)
	case rating < minRating || rating > maxRating:
		return fmt.Errorf("%w: rating must be 1..5", ErrInvalid)
	case utf8.RuneCountInString(strings.TrimSpace(text)) == 0:
		return fmt.Errorf("%w: text is required", ErrInvalid)
	case utf8.RuneCountInString(text) > 2000:
		return fmt.Errorf("%w: text longer than 2000 runes", ErrInvalid)
	default:
		return nil
	}
}
