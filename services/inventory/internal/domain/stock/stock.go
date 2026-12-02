// Package stock is the inventory domain: stock levels, reservations and the
// all-or-nothing reserve/release vocabulary. Stdlib-only, like every domain.
package stock

import "errors"

// ItemQuantity is one line of a reservation request.
type ItemQuantity struct {
	SKU      string
	Quantity int32
}

// InsufficientItem reports a SKU that could not be reserved.
type InsufficientItem struct {
	SKU       string
	Requested int32
	Available int32
}

// Reservation is an active hold on stock for one order.
type Reservation struct {
	ReservationID string
	OrderID       string
	Items         []ItemQuantity
}

var (
	// ErrNotFound means the SKU is unknown to the inventory.
	ErrNotFound = errors.New("stock: not found")
	// ErrInvalid signals malformed reservation input.
	ErrInvalid = errors.New("stock: invalid")
)
