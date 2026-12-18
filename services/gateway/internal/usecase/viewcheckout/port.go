// Package viewcheckout is the gateway's application layer for orders.
// Unlike reads, writes are never degraded: a failed checkout surfaces as an
// error, and the storefront asks the user to retry.
package viewcheckout

import (
	"context"
	"errors"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

// ErrInvalidQuery signals malformed order input from the client.
var ErrInvalidQuery = errors.New("viewcheckout: invalid query")

// CreateCmd is a storefront order request.
type CreateCmd struct {
	UserID         string
	Items          []view.ItemQuantity
	IdempotencyKey string
	// Checkout-page choices; DeliveryMethod "" = courier.
	DeliveryMethod string
	Address        string
	PromoCode      string
}

// SkuRevenue is one top-selling merchant line.
type SkuRevenue struct {
	SKU          string `json:"sku"`
	Title        string `json:"title"`
	Qty          int64  `json:"qty"`
	RevenueMinor int64  `json:"revenue_minor"`
}

// SellerStats is the cabinet dashboard rollup.
type SellerStats struct {
	PaidOrders   int64        `json:"paid_orders"`
	RevenueMinor int64        `json:"revenue_minor"`
	Currency     string       `json:"currency"`
	Top          []SkuRevenue `json:"top"`
}

// SellerOrderLine is one merchant line inside a seller order.
type SellerOrderLine struct {
	SKU            string `json:"sku"`
	Title          string `json:"title"`
	Quantity       int32  `json:"quantity"`
	RevenueMinor   int64  `json:"revenue_minor"`
	ShippingStatus string `json:"shipping_status"`
}

// SellerOrder is one order carrying merchant lines.
type SellerOrder struct {
	ID           string            `json:"id"`
	Status       string            `json:"status"`
	RevenueMinor int64             `json:"revenue_minor"`
	Currency     string            `json:"currency"`
	CreatedAt    string            `json:"created_at"`
	Lines        []SellerOrderLine `json:"lines"`
}

// ShippingLine is the result of a seller shipping update.
type ShippingLine struct {
	SKU    string `json:"sku"`
	Status string `json:"status"`
}

// FinanceLine is one settled order line of the merchant's finance report.
type FinanceLine struct {
	OrderID           string  `json:"order_id"`
	CreatedAt         string  `json:"created_at"`
	SKU               string  `json:"sku"`
	Title             string  `json:"title"`
	Quantity          int32   `json:"quantity"`
	RevenueMinor      int64   `json:"revenue_minor"`
	CommissionPercent float64 `json:"commission_percent"`
	FeeMinor          int64   `json:"platform_fee_minor"`
	PayoutMinor       int64   `json:"payout_minor"`
	OrderStatus       string  `json:"order_status"`
}

// FinanceTotals aggregates every paid line of the merchant.
type FinanceTotals struct {
	RevenueMinor int64  `json:"revenue_minor"`
	FeesMinor    int64  `json:"fees_minor"`
	PayoutMinor  int64  `json:"payout_minor"`
	PaidLines    int32  `json:"paid_lines"`
	Currency     string `json:"currency"`
}

// FinanceReport is one page of the report plus the grand totals.
type FinanceReport struct {
	Lines      []FinanceLine `json:"lines"`
	Totals     FinanceTotals `json:"totals"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

// PickupPoint is one issue point of the delivery network.
type PickupPoint struct {
	ID      string
	Title   string
	City    string
	Address string
}

// OrderPage is one keyset page of the user's order history.
type OrderPage struct {
	Orders     []view.Order
	NextCursor string
}

// CheckoutPort is the driven port for the checkout service.
type CheckoutPort interface {
	CreateOrder(ctx context.Context, cmd CreateCmd) (view.Order, error)
	GetOrder(ctx context.Context, id string) (view.Order, error)
	ListOrders(ctx context.Context, userID, cursor string, limit int) (OrderPage, error)
	// FrequentlyTogether returns SKUs most often co-ordered with the anchor.
	FrequentlyTogether(ctx context.Context, sku string, limit int) ([]string, error)
	// Cancel cancels a pending/reserved order (compensation release).
	Cancel(ctx context.Context, id string) (view.Order, error)
	// PickupPoints lists the active issue points of the delivery network.
	PickupPoints(ctx context.Context, city string) ([]PickupPoint, error)
	// SellerStats rolls up 30-day paid revenue for the merchant.
	SellerStats(ctx context.Context, merchantID string) (SellerStats, error)
	// ListSellerOrders returns the merchant's orders, newest first.
	ListSellerOrders(ctx context.Context, merchantID, cursor string, limit int) ([]SellerOrder, string, error)
	// SellerFinance pages the merchant commission report (S6).
	SellerFinance(ctx context.Context, merchantID, cursor string, limit int) (FinanceReport, error)
	// SetLineShipping advances the shipping status of one merchant line.
	SetLineShipping(ctx context.Context, orderID, sku, merchantID, status string) (ShippingLine, error)
}
