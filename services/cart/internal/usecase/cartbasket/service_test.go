package cartbasket

import (
	"context"
	"errors"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/cart/internal/domain/cart"
)

type fakeRepo struct {
	saved     map[string]cart.Cart
	deleted   []string
	err       error
	corrupted map[string]string // raw junk documents
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{saved: map[string]cart.Cart{}, corrupted: map[string]string{}}
}

func (f *fakeRepo) Load(_ context.Context, sessionID string) (cart.Cart, error) {
	if f.err != nil {
		return cart.Cart{}, f.err
	}
	if raw, ok := f.corrupted[sessionID]; ok {
		// The adapter swallows corrupted documents; emulate by returning empty.
		_ = raw
		return cart.Cart{SessionID: sessionID}, nil
	}
	if c, ok := f.saved[sessionID]; ok {
		return c, nil
	}
	return cart.Cart{SessionID: sessionID}, nil
}

func (f *fakeRepo) Save(_ context.Context, c cart.Cart) error {
	if f.err != nil {
		return f.err
	}
	f.saved[c.SessionID] = c
	return nil
}

func (f *fakeRepo) Delete(_ context.Context, sessionID string) error {
	f.deleted = append(f.deleted, sessionID)
	delete(f.saved, sessionID)
	return nil
}

func TestAddItemMergesAndSorts(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.AddItem(ctx, "s1", "HM-B", 2); err != nil {
		t.Fatalf("add B: %v", err)
	}
	c, err := svc.AddItem(ctx, "s1", "HM-A", 1)
	if err != nil {
		t.Fatalf("add A: %v", err)
	}
	c, err = svc.AddItem(ctx, "s1", "HM-B", 3)
	if err != nil {
		t.Fatalf("add B again: %v", err)
	}
	if len(c.Items) != 2 || c.Items[0].SKU != "HM-A" || c.Items[1].Quantity != 5 {
		t.Fatalf("merge/sort broken: %+v", c.Items)
	}
}

func TestAddItemQuantityBounds(t *testing.T) {
	t.Parallel()

	svc := NewService(newFakeRepo())
	ctx := context.Background()

	if _, err := svc.AddItem(ctx, "s1", "HM-A", 0); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("qty 0: %v", err)
	}
	if _, err := svc.AddItem(ctx, "s1", "HM-A", 101); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("qty 101: %v", err)
	}
	if _, err := svc.AddItem(ctx, "s1", "HM-A", 60); err != nil {
		t.Fatalf("qty 60: %v", err)
	}
	// Merged total over the cap is rejected too.
	if _, err := svc.AddItem(ctx, "s1", "HM-A", 60); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("merged 120: %v", err)
	}
}

func TestGetEmptyAndRemove(t *testing.T) {
	t.Parallel()

	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()

	c, err := svc.Get(ctx, "ghost")
	if err != nil || len(c.Items) != 0 {
		t.Fatalf("empty cart expected: %+v err=%v", c, err)
	}

	if _, err := svc.AddItem(ctx, "s2", "HM-A", 1); err != nil {
		t.Fatalf("add: %v", err)
	}
	c, err = svc.Remove(ctx, "s2", "HM-A")
	if err != nil || len(c.Items) != 0 {
		t.Fatalf("remove: %+v err=%v", c, err)
	}

	if err := svc.Clear(ctx, "s2"); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if len(repo.deleted) != 1 || repo.deleted[0] != "s2" {
		t.Fatalf("delete calls: %v", repo.deleted)
	}
}

func TestValidation(t *testing.T) {
	t.Parallel()

	svc := NewService(newFakeRepo())
	ctx := context.Background()
	if _, err := svc.AddItem(ctx, "", "HM-A", 1); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty session: %v", err)
	}
	if _, err := svc.Get(ctx, ""); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty session get: %v", err)
	}
}
