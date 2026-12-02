package view

// Cart is the storefront representation of a session cart.
type Cart struct {
	Items []CartItem `json:"items,omitempty"`
}

// CartItem is one cart line.
type CartItem struct {
	SKU      string `json:"sku"`
	Quantity int32  `json:"quantity"`
}
