package cartbasket

import (
	"context"
	"fmt"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/services/cart/internal/domain/cart"
)

// Service orchestrates cart use cases.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// AddItem merges a line into the session's cart.
func (s *Service) AddItem(ctx context.Context, sessionID, sku string, quantity int32) (cart.Cart, error) {
	ctx, done := obs.Span(ctx, "cart.AddItem")
	defer done()

	if err := validateSession(sessionID); err != nil {
		return cart.Cart{}, err
	}
	current, err := s.repo.Load(ctx, sessionID)
	if err != nil {
		return cart.Cart{}, fmt.Errorf("load cart: %w", err)
	}
	next, err := current.AddItem(sku, quantity)
	if err != nil {
		return cart.Cart{}, fmt.Errorf("%w: %s", ErrInvalidQuery, err)
	}
	if err := s.repo.Save(ctx, next); err != nil {
		return cart.Cart{}, fmt.Errorf("save cart: %w", err)
	}
	return next, nil
}

// Get returns the session's cart (empty when none).
func (s *Service) Get(ctx context.Context, sessionID string) (cart.Cart, error) {
	ctx, done := obs.Span(ctx, "cart.Get")
	defer done()

	if err := validateSession(sessionID); err != nil {
		return cart.Cart{}, err
	}
	return s.repo.Load(ctx, sessionID)
}

// Remove drops one line.
func (s *Service) Remove(ctx context.Context, sessionID, sku string) (cart.Cart, error) {
	ctx, done := obs.Span(ctx, "cart.Remove")
	defer done()

	if err := validateSession(sessionID); err != nil {
		return cart.Cart{}, err
	}
	if sku == "" {
		return cart.Cart{}, fmt.Errorf("%w: sku is required", ErrInvalidQuery)
	}
	current, err := s.repo.Load(ctx, sessionID)
	if err != nil {
		return cart.Cart{}, fmt.Errorf("load cart: %w", err)
	}
	next := current.RemoveItem(sku)
	if err := s.repo.Save(ctx, next); err != nil {
		return cart.Cart{}, fmt.Errorf("save cart: %w", err)
	}
	return next, nil
}

// SetQuantity sets an exact line quantity (0 = remove the line).
func (s *Service) SetQuantity(ctx context.Context, sessionID, sku string, quantity int32) (cart.Cart, error) {
	ctx, done := obs.Span(ctx, "cart.SetQuantity")
	defer done()

	if err := validateSession(sessionID); err != nil {
		return cart.Cart{}, err
	}
	if sku == "" {
		return cart.Cart{}, fmt.Errorf("%w: sku is required", ErrInvalidQuery)
	}
	current, err := s.repo.Load(ctx, sessionID)
	if err != nil {
		return cart.Cart{}, fmt.Errorf("load cart: %w", err)
	}
	next, err := current.SetQuantity(sku, quantity)
	if err != nil {
		return cart.Cart{}, fmt.Errorf("%w: %s", ErrInvalidQuery, err)
	}
	if err := s.repo.Save(ctx, next); err != nil {
		return cart.Cart{}, fmt.Errorf("save cart: %w", err)
	}
	return next, nil
}

// Clear wipes the session's cart.
func (s *Service) Clear(ctx context.Context, sessionID string) error {
	ctx, done := obs.Span(ctx, "cart.Clear")
	defer done()

	if err := validateSession(sessionID); err != nil {
		return err
	}
	return s.repo.Delete(ctx, sessionID)
}

// Merge flows the anonymous session cart into the user's cart and wipes
// the session one. Used right after sign-in; safe on an empty guest cart.
func (s *Service) Merge(ctx context.Context, sessionID, userID string) (cart.Cart, error) {
	ctx, done := obs.Span(ctx, "cart.Merge")
	defer done()

	if err := validateSession(sessionID); err != nil {
		return cart.Cart{}, err
	}
	if err := validateSession(userID); err != nil {
		return cart.Cart{}, err
	}
	if sessionID == userID {
		return s.repo.Load(ctx, userID)
	}
	guest, err := s.repo.Load(ctx, sessionID)
	if err != nil {
		return cart.Cart{}, fmt.Errorf("load guest cart: %w", err)
	}
	user, err := s.repo.Load(ctx, userID)
	if err != nil {
		return cart.Cart{}, fmt.Errorf("load user cart: %w", err)
	}
	merged := user.MergeFrom(guest)
	if err := s.repo.Save(ctx, merged); err != nil {
		return cart.Cart{}, fmt.Errorf("save merged cart: %w", err)
	}
	if err := s.repo.Delete(ctx, sessionID); err != nil {
		return cart.Cart{}, fmt.Errorf("delete guest cart: %w", err)
	}
	return merged, nil
}
