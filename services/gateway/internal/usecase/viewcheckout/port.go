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
}

// CheckoutPort is the driven port for the checkout service.
type CheckoutPort interface {
	CreateOrder(ctx context.Context, cmd CreateCmd) (view.Order, error)
	GetOrder(ctx context.Context, id string) (view.Order, error)
}
