// Unit tests for the cart aggregate: quantity bounds, SKU merging, sorting
// and value semantics (mutators return copies, never touch the receiver).
package cart

import (
	"errors"
	"testing"
)

func TestAddItemMergesQuantities(t *testing.T) {
	c := Cart{SessionID: "s-1"}
	c, err := c.AddItem("SKU-B", 2)
	if err != nil {
		t.Fatalf("add b: %v", err)
	}
	c, err = c.AddItem("SKU-A", 1)
	if err != nil {
		t.Fatalf("add a: %v", err)
	}
	c, err = c.AddItem("SKU-B", 3)
	if err != nil {
		t.Fatalf("add b again: %v", err)
	}
	if len(c.Items) != 2 {
		t.Fatalf("want 2 lines, got %d: %+v", len(c.Items), c.Items)
	}
	// Lines sort by SKU: A first, B carries the summed quantity.
	if c.Items[0].SKU != "SKU-A" || c.Items[1].SKU != "SKU-B" || c.Items[1].Quantity != 5 {
		t.Fatalf("merge/sort mismatch: %+v", c.Items)
	}
}

func TestAddItemValidation(t *testing.T) {
	c := Cart{}
	if _, err := c.AddItem("", 1); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty sku: want ErrInvalid, got %v", err)
	}
	for _, q := range []int32{0, -1, 101} {
		if _, err := c.AddItem("SKU-A", q); !errors.Is(err, ErrInvalid) {
			t.Fatalf("quantity %d: want ErrInvalid, got %v", q, err)
		}
	}
}

func TestAddItemQuantityCap(t *testing.T) {
	c := Cart{}
	c, err := c.AddItem("SKU-A", 100)
	if err != nil {
		t.Fatalf("add 100: %v", err)
	}
	// One more of the same SKU would exceed the cap; a different SKU is fine.
	if _, err := c.AddItem("SKU-A", 1); !errors.Is(err, ErrInvalid) {
		t.Fatalf("101 same sku: want ErrInvalid, got %v", err)
	}
	c, err = c.AddItem("SKU-B", 100)
	if err != nil {
		t.Fatalf("100 other sku: %v", err)
	}
	if len(c.Items) != 2 {
		t.Fatalf("want 2 lines, got %d", len(c.Items))
	}
}

func TestRemoveItem(t *testing.T) {
	c := Cart{SessionID: "s-1"}
	c, _ = c.AddItem("SKU-A", 1)
	c, _ = c.AddItem("SKU-B", 2)
	c = c.RemoveItem("SKU-A")
	if len(c.Items) != 1 || c.Items[0].SKU != "SKU-B" {
		t.Fatalf("remove mismatch: %+v", c.Items)
	}
	// Removing an absent SKU is a no-op, not an error.
	again := c.RemoveItem("SKU-Z")
	if len(again.Items) != 1 || again.SessionID != "s-1" {
		t.Fatalf("no-op remove mismatch: %+v", again)
	}
}

func TestValueSemantics(t *testing.T) {
	orig := Cart{SessionID: "s-1"}
	orig, _ = orig.AddItem("SKU-A", 1)
	_, err := orig.AddItem("SKU-B", 1)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	// The receiver keeps its own state: the mutator returns a new cart.
	if len(orig.Items) != 1 || orig.Items[0].SKU != "SKU-A" {
		t.Fatalf("receiver mutated: %+v", orig.Items)
	}
}
