package viewcheckout

// Service tests over a scripted port fake: the gateway layer's create
// validation (idempotency key, items) before anything reaches checkout.

import (
	"context"
	"errors"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

type fakeCheckout struct {
	err error
}

func (f *fakeCheckout) CreateOrder(_ context.Context, _ CreateCmd) (view.Order, error) {
	return view.Order{ID: "o-1"}, f.err
}
func (f *fakeCheckout) GetOrder(_ context.Context, _ string) (view.Order, error) {
	return view.Order{}, f.err
}
func (f *fakeCheckout) ListOrders(_ context.Context, _, _ string, _ int) (OrderPage, error) {
	return OrderPage{}, f.err
}
func (f *fakeCheckout) FrequentlyTogether(_ context.Context, _ string, _ int) ([]string, error) {
	return []string{"HM-B"}, f.err
}
func (f *fakeCheckout) Cancel(_ context.Context, _ string) (view.Order, error) {
	return view.Order{}, f.err
}
func (f *fakeCheckout) PickupPoints(_ context.Context, _ string) ([]PickupPoint, error) {
	return []PickupPoint{{ID: "pvz-1"}}, f.err
}
func (f *fakeCheckout) SellerStats(_ context.Context, _ string) (SellerStats, error) {
	return SellerStats{}, f.err
}
func (f *fakeCheckout) ListSellerOrders(_ context.Context, _, _ string, _ int) ([]SellerOrder, string, error) {
	return nil, "", f.err
}
func (f *fakeCheckout) SellerFinance(_ context.Context, _, _ string, _ int) (FinanceReport, error) {
	return FinanceReport{}, f.err
}
func (f *fakeCheckout) SetLineShipping(_ context.Context, _, _, _, _ string) (ShippingLine, error) {
	return ShippingLine{}, f.err
}

func TestCreateValidatesIdempotencyAndItems(t *testing.T) {
	svc := NewService(&fakeCheckout{})
	ctx := context.Background()

	if _, err := svc.Create(ctx, CreateCmd{UserID: "u-1"}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("missing key: %v", err)
	}
	if _, err := svc.Create(ctx, CreateCmd{UserID: "u-1", IdempotencyKey: "k"}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("missing items: %v", err)
	}
	o, err := svc.Create(ctx, CreateCmd{
		UserID: "u-1", IdempotencyKey: "k",
		Items: []view.ItemQuantity{{SKU: "HM-A", Quantity: 1}},
	})
	if err != nil || o.ID != "o-1" {
		t.Fatalf("valid create: %+v err=%v", o, err)
	}
}

func TestPassThroughs(t *testing.T) {
	svc := NewService(&fakeCheckout{})
	ctx := context.Background()

	if _, err := svc.Get(ctx, "o-1"); err != nil {
		t.Fatalf("get: %v", err)
	}
	if _, err := svc.List(ctx, "u-1", "", 10); err != nil {
		t.Fatalf("list: %v", err)
	}
	if _, err := svc.Cancel(ctx, "o-1"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := svc.PickupPoints(ctx, ""); err != nil {
		t.Fatalf("pickup points: %v", err)
	}
	skus, err := svc.FrequentlyOrderedWith(ctx, "HM-A", 5)
	if err != nil || len(skus) != 1 {
		t.Fatalf("frequently: %v", err)
	}
	if _, err := svc.SellerStats(ctx, "m-1"); err != nil {
		t.Fatalf("stats: %v", err)
	}
	if _, _, err := svc.ListSellerOrders(ctx, "m-1", "", 10); err != nil {
		t.Fatalf("seller orders: %v", err)
	}
	if _, err := svc.SellerFinance(ctx, "m-1", "", 10); err != nil {
		t.Fatalf("finance: %v", err)
	}
	if _, err := svc.SetLineShipping(ctx, "o-1", "HM-A", "m-1", "collecting"); err != nil {
		t.Fatalf("shipping: %v", err)
	}
}
