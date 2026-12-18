// Package order is the checkout domain: the Order aggregate, its saga
// status machine and invariants. Stdlib-only.
package order

import (
	"errors"
	"fmt"
	"unicode/utf8"
)

// Status is the saga state visible to clients.
type Status string

const (
	// StatusPending: created, saga in flight (reserving / paying). A pending
	// order can be resumed by an idempotent retry.
	StatusPending Status = "pending"
	// StatusReserved: stock held, payment not settled yet (intermediate).
	StatusReserved Status = "reserved"
	// StatusPaid: stock reserved, payment succeeded. Terminal.
	StatusPaid Status = "paid"
	// StatusCancelled: compensated (reservation released). Terminal.
	StatusCancelled Status = "cancelled"
	// StatusFailed: terminal failure without compensation obligations.
	StatusFailed Status = "failed"
)

// Machine-readable failure reasons.
const (
	FailureInsufficientStock = "insufficient_stock"
	FailurePaymentDeclined   = "payment_declined"
)

// Money is a value object: minor units + ISO 4217 code.
type Money struct {
	MinorUnits int64
	Currency   string
}

// ItemQuantity is an order line request (sku + amount).
type ItemQuantity struct {
	SKU      string
	Quantity int32
}

// Item is an order line with catalog snapshots taken at order time.
// UnitPrice is the EFFECTIVE price: base catalog price minus an active
// campaign discount (DiscountPercent, CampaignID) when one applied.
type Item struct {
	SKU             string
	Title           string
	Quantity        int32
	UnitPrice       Money
	DiscountPercent int32
	CampaignID      string
	// MerchantID snapshots the selling merchant at order time.
	MerchantID string
	// Commission snapshot (S6): tariff percent and the frozen platform
	// fee, both fixed at order time (later tariff changes never rewrite
	// financial history).
	CommissionPercent float64
	PlatformFeeMinor  int64
	// FBS-lite shipping lifecycle on the line (S4).
	ShippingStatus string
}

// Insufficient reports a SKU that could not be reserved.
type Insufficient struct {
	SKU       string
	Requested int32
	Available int32
}

// Order is the checkout aggregate root.
type Order struct {
	ID            string
	UserID        string
	Status        Status
	Items         []Item
	Total         Money
	FailureReason string
	Insufficient  []Insufficient
	PaymentTxID   string
	// Checkout-page choices: delivery method ("pvz"/"courier"), the free
	// text address (or pickup point title), the applied promo code and the
	// discount it subtracted from the items subtotal.
	DeliveryMethod string
	Address        string
	PromoCode      string
	DiscountMinor  int64
}

var (
	// ErrNotFound means no order matches the identifier.
	ErrNotFound = errors.New("order: not found")
	// ErrInvalid signals malformed order input.
	ErrInvalid = errors.New("order: invalid")
	// ErrTransition signals an invalid saga state transition.
	ErrTransition = errors.New("order: invalid transition")
)

// New builds a PENDING order from price-snapshotted items and computes the
// total. All items must share one currency.
func New(id, userID string, items []Item) (Order, error) {
	if id == "" {
		return Order{}, fmt.Errorf("%w: id is required", ErrInvalid)
	}
	if len(items) == 0 {
		return Order{}, fmt.Errorf("%w: at least one item is required", ErrInvalid)
	}
	var total int64
	currency := ""
	for _, it := range items {
		if it.SKU == "" || utf8.RuneCountInString(it.Title) == 0 {
			return Order{}, fmt.Errorf("%w: sku and title are required", ErrInvalid)
		}
		if it.Quantity <= 0 {
			return Order{}, fmt.Errorf("%w: quantity must be positive", ErrInvalid)
		}
		if it.UnitPrice.MinorUnits < 0 || !isValidCurrency(it.UnitPrice.Currency) {
			return Order{}, fmt.Errorf("%w: invalid unit price for %s", ErrInvalid, it.SKU)
		}
		if currency == "" {
			currency = it.UnitPrice.Currency
		}
		if it.UnitPrice.Currency != currency {
			return Order{}, fmt.Errorf("%w: mixed currencies in one order", ErrInvalid)
		}
		total += it.UnitPrice.MinorUnits * int64(it.Quantity)
	}
	return Order{
		ID:     id,
		UserID: userID,
		Status: StatusPending,
		Items:  items,
		Total:  Money{MinorUnits: total, Currency: currency},
	}, nil
}

// ToReserved is the intermediate saga state after a successful reservation.
func (o *Order) ToReserved() error {
	if o.Status != StatusPending {
		return fmt.Errorf("%w: reserved from %s", ErrTransition, o.Status)
	}
	o.Status = StatusReserved
	return nil
}

// ToPaid closes the saga successfully.
func (o *Order) ToPaid(paymentTxID string) error {
	if o.Status != StatusPending && o.Status != StatusReserved {
		return fmt.Errorf("%w: paid from %s", ErrTransition, o.Status)
	}
	o.Status = StatusPaid
	o.PaymentTxID = paymentTxID
	return nil
}

// ToCancelled compensates: the reservation was released after a failure.
func (o *Order) ToCancelled(reason string, insufficient []Insufficient) error {
	if o.Status != StatusPending && o.Status != StatusReserved {
		return fmt.Errorf("%w: cancelled from %s", ErrTransition, o.Status)
	}
	o.Status = StatusCancelled
	o.FailureReason = reason
	o.Insufficient = insufficient
	return nil
}

// ToFailed terminates the order without compensation obligations.
func (o *Order) ToFailed(reason string) error {
	if o.Status != StatusPending {
		return fmt.Errorf("%w: failed from %s", ErrTransition, o.Status)
	}
	o.Status = StatusFailed
	o.FailureReason = reason
	return nil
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
