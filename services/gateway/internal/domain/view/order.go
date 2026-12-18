package view

import "errors"

// ItemQuantity is one line of a storefront order request.
type ItemQuantity struct {
	SKU      string
	Quantity int32
}

// Insufficient reports a SKU that could not be reserved.
type Insufficient struct {
	SKU       string
	Requested int32
	Available int32
}

// OrderItem is a line of an order with its price snapshot.
type OrderItem struct {
	SKU            string
	Title          string
	Quantity       int32
	UnitPrice      Money
	ShippingStatus string
}

// Order is the storefront representation of an order and its saga state.
type Order struct {
	ID            string
	Status        string
	Items         []OrderItem
	Total         Money
	FailureReason string
	Insufficient  []Insufficient
	PaymentTxID   string
	// Checkout-page choices and the applied promo discount.
	DeliveryMethod string
	Address        string
	PromoCode      string
	DiscountMinor  int64
}

// ErrOrderNotFound means the order does not exist (or is not visible).
var ErrOrderNotFound = errors.New("view: order not found")
