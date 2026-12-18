package viewcheckout

import (
	"context"
	"fmt"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

// Service orchestrates order use cases.
type Service struct {
	checkout CheckoutPort
}

func NewService(checkout CheckoutPort) *Service {
	return &Service{checkout: checkout}
}

// Create passes the order request downstream. Errors are real failures:
// writes never degrade into fake success.
// PickupPoints lists the delivery network; trouble degrades to empty.
func (s *Service) PickupPoints(ctx context.Context, city string) ([]PickupPoint, error) {
	ctx, done := obs.Span(ctx, "viewcheckout.PickupPoints")
	defer done()

	points, err := s.checkout.PickupPoints(ctx, city)
	if err != nil {
		// Degrade to an empty network; the checkout picker handles it.
		return []PickupPoint{}, nil
	}
	return points, nil
}

// Cancel cancels a pending/reserved order; errors surface to the transport.
func (s *Service) Cancel(ctx context.Context, id string) (view.Order, error) {
	ctx, done := obs.Span(ctx, "viewcheckout.Cancel")
	defer done()

	if id == "" {
		return view.Order{}, fmt.Errorf("%w: id is required", ErrInvalidQuery)
	}
	return s.checkout.Cancel(ctx, id)
}

// FrequentlyOrderedWith returns SKUs most often co-ordered with the anchor.
// Degradation contract: checkout trouble yields an empty list.
func (s *Service) FrequentlyOrderedWith(ctx context.Context, sku string, limit int) ([]string, error) {
	ctx, done := obs.Span(ctx, "viewcheckout.FrequentlyOrderedWith")
	defer done()

	if sku == "" {
		return []string{}, nil
	}
	if limit <= 0 || limit > 10 {
		limit = 5
	}
	skus, err := s.checkout.FrequentlyTogether(ctx, sku, limit)
	if err != nil {
		// The transport layer degrades to an empty block.
		return []string{}, err
	}
	return skus, nil
}

func (s *Service) Create(ctx context.Context, cmd CreateCmd) (view.Order, error) {
	ctx, done := obs.Span(ctx, "viewcheckout.Create")
	defer done()

	if cmd.IdempotencyKey == "" {
		return view.Order{}, fmt.Errorf("%w: idempotency_key is required", ErrInvalidQuery)
	}
	if len(cmd.Items) == 0 {
		return view.Order{}, fmt.Errorf("%w: items are required", ErrInvalidQuery)
	}
	return s.checkout.CreateOrder(ctx, cmd)
}

// Get returns one order for the storefront.
func (s *Service) Get(ctx context.Context, id string) (view.Order, error) {
	ctx, done := obs.Span(ctx, "viewcheckout.Get")
	defer done()

	if id == "" {
		return view.Order{}, fmt.Errorf("%w: id is required", ErrInvalidQuery)
	}
	return s.checkout.GetOrder(ctx, id)
}

// List returns one page of the user's order history, newest first.
func (s *Service) List(ctx context.Context, userID, cursor string, limit int) (OrderPage, error) {
	if userID == "" {
		return OrderPage{}, ErrInvalidQuery
	}
	return s.checkout.ListOrders(ctx, userID, cursor, limit)
}

// SellerFinance pages the merchant commission report (S6).
func (s *Service) SellerFinance(ctx context.Context, merchantID, cursor string, limit int) (FinanceReport, error) {
	ctx, done := obs.Span(ctx, "viewcheckout.SellerFinance")
	defer done()

	return s.checkout.SellerFinance(ctx, merchantID, cursor, limit)
}

// SellerStats rolls up the 30-day paid revenue of a merchant.
func (s *Service) SellerStats(ctx context.Context, merchantID string) (SellerStats, error) {
	return s.checkout.SellerStats(ctx, merchantID)
}

// ListSellerOrders returns one page of the merchant's orders.
func (s *Service) ListSellerOrders(ctx context.Context, merchantID, cursor string, limit int) ([]SellerOrder, string, error) {
	return s.checkout.ListSellerOrders(ctx, merchantID, cursor, limit)
}

// SetLineShipping advances the shipping status of one merchant line.
func (s *Service) SetLineShipping(ctx context.Context, orderID, sku, merchantID, status string) (ShippingLine, error) {
	return s.checkout.SetLineShipping(ctx, orderID, sku, merchantID, status)
}
