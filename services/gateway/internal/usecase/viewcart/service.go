package viewcart

import (
	"context"
	"fmt"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

// Service orchestrates cart use cases.
type Service struct {
	cart CartPort
}

func NewService(cart CartPort) *Service {
	return &Service{cart: cart}
}

// Add merges one line into the session cart and returns the fresh cart.
func (s *Service) Add(ctx context.Context, sessionID, userID, sku string, quantity int32) (view.Cart, error) {
	ctx, done := obs.Span(ctx, "viewcart.Add")
	defer done()

	if sessionID == "" {
		return view.Cart{}, fmt.Errorf("%w: session id is required", ErrInvalidQuery)
	}
	if sku == "" {
		return view.Cart{}, fmt.Errorf("%w: sku is required", ErrInvalidQuery)
	}
	if quantity <= 0 || quantity > 100 {
		return view.Cart{}, fmt.Errorf("%w: quantity must be between 1 and 100", ErrInvalidQuery)
	}
	return s.cart.AddItem(ctx, sessionID, userID, sku, quantity)
}

// Get returns the session cart (empty when none).
func (s *Service) Get(ctx context.Context, sessionID, userID string) (view.Cart, error) {
	ctx, done := obs.Span(ctx, "viewcart.Get")
	defer done()

	if sessionID == "" {
		return view.Cart{}, fmt.Errorf("%w: session id is required", ErrInvalidQuery)
	}
	return s.cart.Get(ctx, sessionID, userID)
}

// Remove drops one line and returns the fresh cart.
func (s *Service) Remove(ctx context.Context, sessionID, userID, sku string) (view.Cart, error) {
	ctx, done := obs.Span(ctx, "viewcart.Remove")
	defer done()

	if sessionID == "" || sku == "" {
		return view.Cart{}, fmt.Errorf("%w: session id and sku are required", ErrInvalidQuery)
	}
	return s.cart.RemoveItem(ctx, sessionID, userID, sku)
}

// SetQuantity sets an exact line quantity in the owner's cart (0 removes).
func (s *Service) SetQuantity(ctx context.Context, sessionID, userID, sku string, quantity int32) (view.Cart, error) {
	if sku == "" {
		return view.Cart{}, fmt.Errorf("%w: sku is required", ErrInvalidQuery)
	}
	return s.cart.SetQuantity(ctx, sessionID, userID, sku, quantity)
}

// Clear wipes the session cart.
func (s *Service) Clear(ctx context.Context, sessionID, userID string) error {
	ctx, done := obs.Span(ctx, "viewcart.Clear")
	defer done()

	if sessionID == "" {
		return fmt.Errorf("%w: session id is required", ErrInvalidQuery)
	}
	return s.cart.Clear(ctx, sessionID, userID)
}

// Merge flows the anonymous session cart into the signed-in user's cart.
// Used right after sign-in; a missing guest cart is a no-op.
func (s *Service) Merge(ctx context.Context, sessionID, userID string) (view.Cart, error) {
	ctx, done := obs.Span(ctx, "viewcart.Merge")
	defer done()

	if sessionID == "" || userID == "" {
		return view.Cart{}, fmt.Errorf("%w: session id and user id are required", ErrInvalidQuery)
	}
	return s.cart.Merge(ctx, sessionID, userID)
}
