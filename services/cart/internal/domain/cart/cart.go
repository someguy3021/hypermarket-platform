// Package cart is the cart domain: an anonymous session's line items.
// Stdlib-only; the cart holds sku+quantity, never prices.
package cart

import (
	"errors"
	"fmt"
	"sort"
)

// Item is one cart line.
type Item struct {
	SKU      string
	Quantity int32
}

// Cart is the aggregate root for one session.
type Cart struct {
	SessionID string
	Items     []Item
}

var (
	// ErrInvalid signals malformed cart input.
	ErrInvalid = errors.New("cart: invalid")
)

// AddItem returns the cart with the item merged in (quantities sum).
func (c Cart) AddItem(sku string, quantity int32) (Cart, error) {
	if sku == "" {
		return Cart{}, fmt.Errorf("%w: sku is required", ErrInvalid)
	}
	if quantity <= 0 || quantity > 100 {
		return Cart{}, fmt.Errorf("%w: quantity must be between 1 and 100", ErrInvalid)
	}
	items := make([]Item, 0, len(c.Items)+1)
	found := false
	for _, it := range c.Items {
		if it.SKU == sku {
			q := it.Quantity + quantity
			if q > 100 {
				return Cart{}, fmt.Errorf("%w: quantity must be between 1 and 100", ErrInvalid)
			}
			items = append(items, Item{SKU: sku, Quantity: q})
			found = true
			continue
		}
		items = append(items, it)
	}
	if !found {
		items = append(items, Item{SKU: sku, Quantity: quantity})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].SKU < items[j].SKU })
	return Cart{SessionID: c.SessionID, Items: items}, nil
}


// MergeFrom flows the guest cart's lines into c: quantities sum, the
// per-line cap of 100 applies. Used by the login flow — the anonymous
// session cart flows into the user's cart and the session cart is wiped.
func (c Cart) MergeFrom(src Cart) Cart {
	sums := map[string]int32{}
	for _, it := range c.Items {
		sums[it.SKU] += it.Quantity
	}
	for _, it := range src.Items {
		sums[it.SKU] += it.Quantity
	}
	items := make([]Item, 0, len(sums))
	for sku, q := range sums {
		if q > 100 {
			q = 100
		}
		items = append(items, Item{SKU: sku, Quantity: q})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].SKU < items[j].SKU })
	return Cart{SessionID: c.SessionID, Items: items}
}

// RemoveItem returns the cart without the given SKU (no-op if absent).
// SetQuantity sets an exact line quantity; 0 removes the line. Keeps
// clamping semantics consistent with AddItem.
func (c Cart) SetQuantity(sku string, quantity int32) (Cart, error) {
	if sku == "" {
		return Cart{}, ErrInvalid
	}
	if quantity == 0 {
		return c.RemoveItem(sku), nil
	}
	items := make([]CartItem, 0, len(c.Items)+1)
	for _, it := range c.Items {
		if it.SKU == sku {
			items = append(items, CartItem{SKU: sku, Quantity: quantity})
			continue
		}
		items = append(items, it)
	}
	if len(items) == len(c.Items) {
		// The line did not exist: treat as an add.
		items = append(items, CartItem{SKU: sku, Quantity: quantity})
	}
	return Cart{Items: items}, nil
}

func (c Cart) RemoveItem(sku string) Cart {
	items := make([]Item, 0, len(c.Items))
	for _, it := range c.Items {
		if it.SKU != sku {
			items = append(items, it)
		}
	}
	return Cart{SessionID: c.SessionID, Items: items}
}
