package viewcart

// Service tests over a scripted port fake: the gateway layer's input
// validation (owner, sku, quantity bounds) before anything reaches cart.

import (
	"context"
	"errors"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

type fakeCart struct {
	err error
}

func (f *fakeCart) AddItem(_ context.Context, _, _, _ string, _ int32) (view.Cart, error) {
	return view.Cart{}, f.err
}
func (f *fakeCart) Get(_ context.Context, _, _ string) (view.Cart, error) {
	return view.Cart{}, f.err
}
func (f *fakeCart) RemoveItem(_ context.Context, _, _, _ string) (view.Cart, error) {
	return view.Cart{}, f.err
}
func (f *fakeCart) SetQuantity(_ context.Context, _, _, _ string, _ int32) (view.Cart, error) {
	return view.Cart{}, f.err
}
func (f *fakeCart) Clear(_ context.Context, _, _ string) error { return f.err }
func (f *fakeCart) Merge(_ context.Context, _, _ string) (view.Cart, error) {
	return view.Cart{}, f.err
}

func TestAddValidatesOwnerSkuQuantity(t *testing.T) {
	svc := NewService(&fakeCart{})
	ctx := context.Background()

	if _, err := svc.Add(ctx, "", "u-1", "HM-A", 1); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty session: %v", err)
	}
	if _, err := svc.Add(ctx, "s-1", "u-1", "", 1); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty sku: %v", err)
	}
	for _, qty := range []int32{0, -1, 101} {
		if _, err := svc.Add(ctx, "s-1", "u-1", "HM-A", qty); !errors.Is(err, ErrInvalidQuery) {
			t.Fatalf("quantity %d: %v", qty, err)
		}
	}
	if _, err := svc.Add(ctx, "s-1", "u-1", "HM-A", 1); err != nil {
		t.Fatalf("valid add: %v", err)
	}
}

func TestGetRequiresSession(t *testing.T) {
	svc := NewService(&fakeCart{})
	if _, err := svc.Get(context.Background(), "", ""); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty session: %v", err)
	}
}

func TestClearAndMergeDelegate(t *testing.T) {
	svc := NewService(&fakeCart{})
	ctx := context.Background()
	if err := svc.Clear(ctx, "s-1", "u-1"); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if _, err := svc.Merge(ctx, "s-1", "u-1"); err != nil {
		t.Fatalf("merge: %v", err)
	}
}
