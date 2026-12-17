// Package viewcheckout is the gateway's application layer for orders.
// Unlike reads, writes are never degraded: a failed checkout surfaces as an
// error, and the storefront asks the user to retry.
package viewcheckout

import (
	"context"
	"errors"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

// ErrInvalidQuery signals malformed order input from the client.
var ErrInvalidQuery = errors.New("viewcheckout: invalid query")

// CreateCmd is a storefront order request.
type CreateCmd struct {
	UserID         string
	Items          []view.ItemQuantity
	IdempotencyKey string
	// Checkout-page choices; DeliveryMethod "" = courier.
	DeliveryMethod string
	Address        string
	PromoCode      string
}

// PickupPoint is one issue point of the delivery network.
type PickupPoint struct {
	ID      string
	Title   string
	City    string
	Address string
}

// OrderPage is one keyset page of the user's order history.
type OrderPage struct {
	Orders     []view.Order
	NextCursor string
}

// CheckoutPort is the driven port for the checkout service.
type CheckoutPort interface {
	CreateOrder(ctx context.Context, cmd CreateCmd) (view.Order, error)
	GetOrder(ctx context.Context, id string) (view.Order, error)
	ListOrders(ctx context.Context, userID, cursor string, limit int) (OrderPage, error)
	// FrequentlyTogether returns SKUs most often co-ordered with the anchor.
	FrequentlyTogether(ctx context.Context, sku string, limit int) ([]string, error)
	// Cancel cancels a pending/reserved order (compensation release).
	Cancel(ctx context.Context, id string) (view.Order, error)
	// PickupPoints lists the active issue points of the delivery network.
	PickupPoints(ctx context.Context, city string) ([]PickupPoint, error)
}
