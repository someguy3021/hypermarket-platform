// Package viewcart is the gateway's application layer for carts. The cart
// holds sku+quantity per session; prices are snapshotted by checkout, so
// this layer never touches money.
package viewcart

import (
	"context"
	"errors"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

// ErrInvalidQuery signals malformed cart input.
var ErrInvalidQuery = errors.New("viewcart: invalid query")

// CartPort is the driven port for the cart service. userID wins over
// sessionID when set: a signed-in customer owns the user-keyed cart.
type CartPort interface {
	AddItem(ctx context.Context, sessionID, userID, sku string, quantity int32) (view.Cart, error)
	Get(ctx context.Context, sessionID, userID string) (view.Cart, error)
	RemoveItem(ctx context.Context, sessionID, userID, sku string) (view.Cart, error)
	// SetQuantity sets an exact line quantity (0 removes the line).
	SetQuantity(ctx context.Context, sessionID, userID, sku string, quantity int32) (view.Cart, error)
	Clear(ctx context.Context, sessionID, userID string) error
	Merge(ctx context.Context, sessionID, userID string) (view.Cart, error)
}
