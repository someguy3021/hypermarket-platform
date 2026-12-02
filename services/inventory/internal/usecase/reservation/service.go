package reservation

import (
	"context"
	"fmt"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
)

// Service orchestrates inventory use cases.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Reserve tries to hold stock for an order. A missing or already-reserved
// order just replays (idempotent); insufficient stock is a domain outcome,
// not a transport error.
func (s *Service) Reserve(ctx context.Context, cmd ReserveCmd) (ReserveResult, error) {
	ctx, done := obs.Span(ctx, "reservation.Reserve")
	defer done()

	if cmd.OrderID == "" {
		return ReserveResult{}, fmt.Errorf("%w: order_id is required", ErrInvalidQuery)
	}
	items, err := normalize(cmd.Items)
	if err != nil {
		return ReserveResult{}, fmt.Errorf("%w: %s", ErrInvalidQuery, err)
	}
	return s.repo.Reserve(ctx, ReserveCmd{OrderID: cmd.OrderID, Items: items})
}

// Release is the saga compensation: return a released order's stock. Safe to
// call twice; returns false when there was nothing to release.
func (s *Service) Release(ctx context.Context, orderID string) (bool, error) {
	ctx, done := obs.Span(ctx, "reservation.Release")
	defer done()

	if orderID == "" {
		return false, fmt.Errorf("%w: order_id is required", ErrInvalidQuery)
	}
	return s.repo.Release(ctx, orderID)
}

// Stock returns the stock view for one SKU.
func (s *Service) Stock(ctx context.Context, sku string) (StockView, bool, error) {
	if sku == "" {
		return StockView{}, false, fmt.Errorf("%w: sku is required", ErrInvalidQuery)
	}
	return s.repo.Get(ctx, sku)
}

// Upsert sets the available level for one SKU (admin/seed helper).
func (s *Service) Upsert(ctx context.Context, sku string, available int32) error {
	if sku == "" {
		return fmt.Errorf("%w: sku is required", ErrInvalidQuery)
	}
	if available < 0 {
		return fmt.Errorf("%w: available cannot be negative", ErrInvalidQuery)
	}
	return s.repo.Upsert(ctx, sku, available)
}
