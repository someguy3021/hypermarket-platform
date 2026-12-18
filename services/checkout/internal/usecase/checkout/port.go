// Package checkout is the checkout application layer: the create-order saga
// orchestrated against five ports (catalog, inventory, payments, orders
// repository, outbox). Orchestration is synchronous in stage 2; order events
// are written to the outbox in the same logical step and published via Kafka
// in stage 3.
package checkout

import (
	"context"
	"errors"

	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/domain/order"
)

// Sentinel errors the saga reacts to.
var (
	// ErrInvalidQuery signals malformed create/get input.
	ErrInvalidQuery = errors.New("checkout: invalid query")
	// ErrPaymentDeclined is the payment provider's domain decline.
	ErrPaymentDeclined = errors.New("checkout: payment declined")
	// ErrDuplicateIdempotencyKey is returned by the repository when another
	// creator won the unique(idempotency_key) race.
	ErrDuplicateIdempotencyKey = errors.New("checkout: duplicate idempotency key")
)

// CreateOrderCmd is a retry-safe order request.
type CreateOrderCmd struct {
	UserID         string
	Items          []order.ItemQuantity
	IdempotencyKey string
	// Checkout-page choices; DeliveryMethod "" = courier.
	DeliveryMethod string
	Address        string
	PromoCode      string
}

// Product is the catalog view the saga needs: identity + price snapshot.
type Product struct {
	SKU        string
	Title      string
	MerchantID string
	Price order.Money
}

// CatalogPort provides price snapshots at order time.
type CatalogPort interface {
	GetProductsBySkus(ctx context.Context, skus []string) ([]Product, error)
}

// InventoryPort wraps the reservation saga steps.
type InventoryPort interface {
	// Reserve is all-or-nothing and idempotent per orderID. Insufficient
	// stock is a domain outcome, not an error.
	Reserve(ctx context.Context, orderID string, items []order.ItemQuantity) (reservationID string, insufficient []order.Insufficient, err error)
	// Release is the compensation; idempotent.
	Release(ctx context.Context, orderID string) (bool, error)
}

// PaymentProvider charges the order total. Declines surface as
// ErrPaymentDeclined; a repeat call for the same order must be idempotent.
type PaymentProvider interface {
	Authorize(ctx context.Context, orderID string, total order.Money) (txID string, err error)
}

// SkuRevenue is one top-selling merchant line.
type SkuRevenue struct {
	SKU          string
	Title        string
	Qty          int64
	RevenueMinor int64
}

// Shipping statuses of the FBS-lite line lifecycle.
const (
	ShippingCollecting = "collecting"
	ShippingCollected  = "collected"
	ShippingShipped    = "shipped"
)

// ShippingLine is the result of a seller shipping-status update.
type ShippingLine struct {
	SKU    string
	Status string
}

// SellerStats is the cabinet dashboard rollup.
type SellerStats struct {
	PaidOrders   int64
	RevenueMinor int64
	Currency     string
	Top          []SkuRevenue
}

// SellerOrderLine is one merchant line inside a seller order.
type SellerOrderLine struct {
	SKU          string
	Title        string
	Quantity     int32
	RevenueMinor int64
}

// SellerOrder is one order carrying merchant lines.
type SellerOrder struct {
	ID           string
	Status       string
	RevenueMinor int64
	Currency     string
	CreatedAt    string
	Lines        []SellerOrderLine
}

// FinanceLine is one settled order line in the merchant's finance report
// (S6): the commission snapshot is frozen at order time.
type FinanceLine struct {
	OrderID           string
	CreatedAt         string
	SKU               string
	Title             string
	Quantity          int32
	RevenueMinor      int64
	CommissionPercent float64
	FeeMinor          int64
	PayoutMinor       int64
	OrderStatus       string
}

// FinanceTotals aggregates every paid line of the merchant, regardless of
// the report page.
type FinanceTotals struct {
	RevenueMinor int64
	FeesMinor    int64
	PayoutMinor  int64
	PaidLines    int32
	Currency     string
}

// PickupPoint is one issue point of the delivery network.
type PickupPoint struct {
	ID      string
	Title   string
	City    string
	Address string
	Active  bool
}

// SkuCount is one co-ordered SKU with the number of shared orders.
type SkuCount struct {
	SKU    string
	Orders int64
}

// OrderRepository persists orders and the idempotency mapping.
type OrderRepository interface {
	// Create inserts the PENDING order; a conflicting idempotency key
	// yields ErrDuplicateIdempotencyKey.
	// SellerFinance pages the commission report lines for the merchant;
	// the totals cover all paid lines regardless of the page.
	SellerFinance(ctx context.Context, merchantID, cursor string, limit int) ([]FinanceLine, FinanceTotals, string, error)
	// Create inserts the PENDING order; a conflicting idempotency key
	// yields ErrDuplicateIdempotencyKey.
	Create(ctx context.Context, o order.Order, idempotencyKey string) error
	FindByIdempotencyKey(ctx context.Context, key string) (order.Order, bool, error)
	Get(ctx context.Context, id string) (order.Order, error)
	// SaveStatus persists a saga transition (status, reason, payment tx).
	SaveStatus(ctx context.Context, o order.Order) error
	// ListOrders returns one keyset page, newest first; userID "" = all.
	ListOrders(ctx context.Context, userID, cursor string, limit int) ([]order.Order, string, error)
	// FrequentlyTogether returns the SKUs most often ordered together with
	// the anchor SKU (co-occurrence over past order items).
	FrequentlyTogether(ctx context.Context, sku string, limit int) ([]SkuCount, error)
	// PromoDiscount resolves an active promo code to its percent off;
	// found=false for unknown or inactive codes.
	PromoDiscount(ctx context.Context, code string) (percent int32, found bool, err error)
	// PickupPoints lists the active (or all) issue points of the network.
	PickupPoints(ctx context.Context, city string) ([]PickupPoint, error)
	// SellerStats rolls up 30-day paid revenue for the merchant.
	SellerStats(ctx context.Context, merchantID string) (SellerStats, error)
	// ListSellerOrders returns the merchant's orders, newest first.
	ListSellerOrders(ctx context.Context, merchantID, cursor string, limit int) ([]SellerOrder, string, error)
	// SetLineShipping advances the shipping status of one merchant line
	// (FBS-lite); transitions outside the lifecycle are invalid.
	SetLineShipping(ctx context.Context, orderID, sku, merchantID, status string) (ShippingLine, error)
	// GetLineShipping reads the current shipping status of one merchant line.
	GetLineShipping(ctx context.Context, orderID, sku, merchantID string) (ShippingLine, error)
	// SaveLineShipping persists the new status.
	SaveLineShipping(ctx context.Context, orderID, sku, merchantID, status string) error
}

// OutboxEvent is one transactional message awaiting publication (stage 3).
type OutboxEvent struct {
	AggregateID string
	EventType   string
	Payload     []byte
}

// Event types written to the outbox.
const (
	EventOrderCreated   = "order.created"
	EventOrderPaid      = "order.paid"
	EventOrderCancelled = "order.cancelled"
)

// OutboxRepository stores events transactionally alongside order changes.
type OutboxRepository interface {
	Insert(ctx context.Context, event OutboxEvent) error
}
