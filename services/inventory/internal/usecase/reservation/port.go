// Package reservation is the inventory application layer: use cases over
// stock levels, expressed against the Repository port. All-or-nothing
// reservation and oversell prevention live in the adapter's transactional
// SQL; this package owns validation and the request vocabulary.
package reservation

import (
	"context"
	"errors"
	"sort"

	"github.com/someguy3021/hypermarket-platform/services/inventory/internal/domain/stock"
)

// ErrInvalidQuery signals malformed reservation/stock input.
var ErrInvalidQuery = errors.New("reservation: invalid query")

// ReserveCmd is an all-or-nothing reservation request for one order.
type ReserveCmd struct {
	OrderID string
	Items   []stock.ItemQuantity
}

// ReserveResult is the outcome of a reservation attempt. Exactly one of
// ReservationID / Insufficient is populated.
type ReserveResult struct {
	ReservationID string
	Insufficient  []stock.InsufficientItem
}

// StockView is a read model of one SKU's stock.
type StockView struct {
	SKU       string
	Available int32
	Reserved  int32
}

const (
	minQuantity = 1
	maxQuantity = 1000
)

// Repository is the driven port. Implementations must guarantee:
// Reserve is idempotent per OrderID (one active reservation), all-or-nothing,
// and race-free under concurrent reserve attempts of the same stock.
type Repository interface {
	Reserve(ctx context.Context, cmd ReserveCmd) (ReserveResult, error)
	Release(ctx context.Context, orderID string) (bool, error)
	Get(ctx context.Context, sku string) (StockView, bool, error)
	Upsert(ctx context.Context, sku string, available int32) error
}

// normalize merges duplicate SKUs (quantities sum) and orders items
// deterministically — this keeps lock acquisition order stable, avoiding
// deadlocks between concurrent reservations of overlapping SKUs.
func normalize(items []stock.ItemQuantity) ([]stock.ItemQuantity, error) {
	if len(items) == 0 {
		return nil, errors.New("items are required")
	}
	merged := make(map[string]int32, len(items))
	for _, it := range items {
		if it.SKU == "" {
			return nil, errors.New("sku is required")
		}
		if it.Quantity < minQuantity || it.Quantity > maxQuantity {
			return nil, errors.New("quantity must be between 1 and 1000")
		}
		merged[it.SKU] += it.Quantity
	}
	out := make([]stock.ItemQuantity, 0, len(merged))
	for sku, qty := range merged {
		out = append(out, stock.ItemQuantity{SKU: sku, Quantity: qty})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SKU < out[j].SKU })
	return out, nil
}
