// Package cartbasket is the cart application layer. Storage is a plain
// key-value document per session (Redis in the adapter); the domain owns
// merge/remove semantics so the storage stays dumb.
package cartbasket

import (
	"context"
	"errors"
	"fmt"

	"github.com/someguy3021/hypermarket-platform/services/cart/internal/domain/cart"
)

// ErrInvalidQuery signals malformed cart input.
var ErrInvalidQuery = errors.New("cartbasket: invalid query")

// Repository is the driven port: one cart document per session.
type Repository interface {
	Load(ctx context.Context, sessionID string) (cart.Cart, error)
	Save(ctx context.Context, c cart.Cart) error
	Delete(ctx context.Context, sessionID string) error
}

func validateSession(sessionID string) error {
	if sessionID == "" {
		return fmt.Errorf("%w: session_id is required", ErrInvalidQuery)
	}
	return nil
}
