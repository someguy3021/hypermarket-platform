// Package checkoutgrpc implements viewcheckout.CheckoutPort over
// hm.checkout.v1.
package checkoutgrpc

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	checkoutv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/checkout/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
)

// Client implements viewcheckout.CheckoutPort.
type Client struct {
	checkout checkoutv1.CheckoutServiceClient
	timeout  time.Duration
}

func New(conn *grpc.ClientConn, timeout time.Duration) *Client {
	return &Client{checkout: checkoutv1.NewCheckoutServiceClient(conn), timeout: timeout}
}

func (c *Client) CreateOrder(ctx context.Context, cmd viewcheckout.CreateCmd) (view.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	items := make([]*checkoutv1.ItemQuantity, len(cmd.Items))
	for i, it := range cmd.Items {
		items[i] = &checkoutv1.ItemQuantity{Sku: it.SKU, Quantity: it.Quantity}
	}
	resp, err := c.checkout.CreateOrder(ctx, &checkoutv1.CreateOrderRequest{
		UserId:         cmd.UserID,
		Items:          items,
		IdempotencyKey: cmd.IdempotencyKey,
		DeliveryMethod: cmd.DeliveryMethod,
		Address:        cmd.Address,
		PromoCode:      cmd.PromoCode,
	})
	if err != nil {
		return view.Order{}, translate(err)
	}
	return toView(resp.GetOrder()), nil
}

func (c *Client) GetOrder(ctx context.Context, id string) (view.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.checkout.GetOrder(ctx, &checkoutv1.GetOrderRequest{Id: id})
	if err != nil {
		return view.Order{}, translate(err)
	}
	return toView(resp.GetOrder()), nil
}

func translate(err error) error {
	switch status.Code(err) {
	case codes.NotFound:
		return view.ErrOrderNotFound
	case codes.InvalidArgument:
		return fmt.Errorf("%w: %v", viewcheckout.ErrInvalidQuery, status.Convert(err).Message())
	case codes.OK:
		return nil
	default:
		return fmt.Errorf("checkoutgrpc: %w", err)
	}
}

// statusDomain maps the proto enum to the saga's wire statuses the
// storefront understands (pending/reserved/paid/cancelled/failed). The raw
// enum string ("ORDER_STATUS_CANCELLED") would leak into the order page.
func statusDomain(s checkoutv1.OrderStatus) string {
	switch s {
	case checkoutv1.OrderStatus_ORDER_STATUS_PENDING:
		return "pending"
	case checkoutv1.OrderStatus_ORDER_STATUS_RESERVED:
		return "reserved"
	case checkoutv1.OrderStatus_ORDER_STATUS_PAID:
		return "paid"
	case checkoutv1.OrderStatus_ORDER_STATUS_CANCELLED:
		return "cancelled"
	case checkoutv1.OrderStatus_ORDER_STATUS_FAILED:
		return "failed"
	default:
		return "pending"
	}
}

func toView(o *checkoutv1.Order) view.Order {
	if o == nil {
		return view.Order{}
	}
	price := o.GetTotal()
	out := view.Order{
		ID:             o.GetId(),
		Status:         statusDomain(o.GetStatus()),
		Total:          view.Money{MinorUnits: price.GetMinorUnits(), Currency: price.GetCurrencyCode()},
		FailureReason:  o.GetFailureReason(),
		PaymentTxID:    o.GetPaymentTxId(),
		DeliveryMethod: o.GetDeliveryMethod(),
		Address:        o.GetAddress(),
		PromoCode:      o.GetPromoCode(),
		DiscountMinor:  o.GetDiscountMinor(),
	}
	for _, it := range o.GetItems() {
		unit := it.GetUnitPrice()
		out.Items = append(out.Items, view.OrderItem{
			SKU:            it.GetSku(),
			Title:          it.GetTitle(),
			Quantity:       it.GetQuantity(),
			UnitPrice:      view.Money{MinorUnits: unit.GetMinorUnits(), Currency: unit.GetCurrencyCode()},
			ShippingStatus: it.GetShippingStatus(),
		})
	}
	for _, ins := range o.GetInsufficient() {
		out.Insufficient = append(out.Insufficient, view.Insufficient{
			SKU:       ins.GetSku(),
			Requested: ins.GetRequested(),
			Available: ins.GetAvailable(),
		})
	}
	return out
}

var _ viewcheckout.CheckoutPort = (*Client)(nil)

// ListOrders implements viewcheckout.CheckoutPort: one keyset page of the
// user's order history.
func (c *Client) ListOrders(ctx context.Context, userID, cursor string, limit int) (viewcheckout.OrderPage, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.checkout.ListOrders(ctx, &checkoutv1.ListOrdersRequest{
		UserId:    userID,
		PageToken: cursor,
		PageSize:  int32(limit),
	})
	if err != nil {
		return viewcheckout.OrderPage{}, translate(err)
	}
	page := viewcheckout.OrderPage{NextCursor: resp.GetNextPageToken()}
	for _, o := range resp.GetOrders() {
		page.Orders = append(page.Orders, toView(o))
	}
	return page, nil
}

// FrequentlyTogether returns the SKUs most often co-ordered with the anchor
// SKU (co-occurrence over past orders).
func (c *Client) FrequentlyTogether(ctx context.Context, sku string, limit int) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.checkout.FrequentlyTogether(ctx, &checkoutv1.FrequentlyTogetherRequest{Sku: sku, Limit: int32(limit)})
	if err != nil {
		return nil, fmt.Errorf("checkoutgrpc: frequently together: %w", err)
	}
	out := make([]string, 0, len(resp.GetItems()))
	for _, sc := range resp.GetItems() {
		out = append(out, sc.GetSku())
	}
	return out, nil
}

// Cancel cancels a pending/reserved order (compensation release).
func (c *Client) Cancel(ctx context.Context, id string) (view.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.checkout.CancelOrder(ctx, &checkoutv1.CancelOrderRequest{Id: id})
	if err != nil {
		return view.Order{}, translate(err)
	}
	return toView(resp.GetOrder()), nil
}

// PickupPoints lists the active issue points of the delivery network.
func (c *Client) PickupPoints(ctx context.Context, city string) ([]viewcheckout.PickupPoint, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.checkout.ListPickupPoints(ctx, &checkoutv1.ListPickupPointsRequest{City: city})
	if err != nil {
		return nil, fmt.Errorf("checkoutgrpc: pickup points: %w", err)
	}
	out := make([]viewcheckout.PickupPoint, 0, len(resp.GetPoints()))
	for _, pt := range resp.GetPoints() {
		out = append(out, viewcheckout.PickupPoint{
			ID: pt.GetId(), Title: pt.GetTitle(), City: pt.GetCity(), Address: pt.GetAddress(),
		})
	}
	return out, nil
}

// SellerStats returns the 30-day cabinet rollup for a merchant.
func (c *Client) SellerStats(ctx context.Context, merchantID string) (viewcheckout.SellerStats, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.checkout.SellerStats(ctx, &checkoutv1.SellerStatsRequest{MerchantId: merchantID})
	if err != nil {
		return viewcheckout.SellerStats{}, fmt.Errorf("checkoutgrpc: seller stats: %w", err)
	}
	st := viewcheckout.SellerStats{
		PaidOrders:   resp.GetPaidOrders(),
		RevenueMinor: resp.GetRevenueMinor(),
		Currency:     resp.GetCurrency(),
	}
	for _, t := range resp.GetTop() {
		st.Top = append(st.Top, viewcheckout.SkuRevenue{
			SKU: t.GetSku(), Title: t.GetTitle(), Qty: t.GetQty(), RevenueMinor: t.GetRevenueMinor(),
		})
	}
	return st, nil
}

// SellerFinance returns one page of the commission report plus totals.
func (c *Client) SellerFinance(ctx context.Context, merchantID, cursor string, limit int) (viewcheckout.FinanceReport, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.checkout.SellerFinance(ctx, &checkoutv1.SellerFinanceRequest{
		MerchantId: merchantID,
		PageSize:   int32(limit),
		PageToken:  cursor,
	})
	if err != nil {
		return viewcheckout.FinanceReport{}, fmt.Errorf("checkoutgrpc: seller finance: %w", err)
	}
	rep := viewcheckout.FinanceReport{NextCursor: resp.GetNextPageToken()}
	if t := resp.GetTotals(); t != nil {
		rep.Totals = viewcheckout.FinanceTotals{
			RevenueMinor: t.GetRevenueMinor(),
			FeesMinor:    t.GetFeesMinor(),
			PayoutMinor:  t.GetPayoutMinor(),
			PaidLines:    t.GetPaidLines(),
			Currency:     t.GetCurrency(),
		}
	}
	for _, l := range resp.GetLines() {
		rep.Lines = append(rep.Lines, viewcheckout.FinanceLine{
			OrderID:           l.GetOrderId(),
			CreatedAt:         l.GetCreatedAt(),
			SKU:               l.GetSku(),
			Title:             l.GetTitle(),
			Quantity:          l.GetQuantity(),
			RevenueMinor:      l.GetRevenueMinor(),
			CommissionPercent: l.GetCommissionPercent(),
			FeeMinor:          l.GetPlatformFeeMinor(),
			PayoutMinor:       l.GetPayoutMinor(),
			OrderStatus:       l.GetOrderStatus(),
		})
	}
	return rep, nil
}

// SellerOrderView mirrors the viewcheckout seller order shape for JSON.
// ListSellerOrders returns one page of the merchant's orders.
func (c *Client) ListSellerOrders(ctx context.Context, merchantID, cursor string, limit int) ([]viewcheckout.SellerOrder, string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.checkout.ListSellerOrders(ctx, &checkoutv1.ListSellerOrdersRequest{
		MerchantId: merchantID, Cursor: cursor, Limit: int32(limit),
	})
	if err != nil {
		return nil, "", fmt.Errorf("checkoutgrpc: seller orders: %w", err)
	}
	out := make([]viewcheckout.SellerOrder, 0, len(resp.GetOrders()))
	for _, o := range resp.GetOrders() {
		so := viewcheckout.SellerOrder{
			ID: o.GetId(), Status: o.GetStatus(), RevenueMinor: o.GetRevenueMinor(),
			Currency: o.GetCurrency(), CreatedAt: o.GetCreatedAt(),
		}
		for _, l := range o.GetLines() {
			so.Lines = append(so.Lines, viewcheckout.SellerOrderLine{
				SKU: l.GetSku(), Title: l.GetTitle(), Quantity: l.GetQuantity(),
				RevenueMinor: l.GetRevenueMinor(), ShippingStatus: l.GetShippingStatus(),
			})
		}
		out = append(out, so)
	}
	return out, resp.GetNextCursor(), nil
}

// SetLineShipping advances the shipping status of one merchant line.
func (c *Client) SetLineShipping(ctx context.Context, orderID, sku, merchantID, status string) (viewcheckout.ShippingLine, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.checkout.SetLineShipping(ctx, &checkoutv1.SetLineShippingRequest{
		OrderId: orderID, Sku: sku, MerchantId: merchantID, Status: status,
	})
	if err != nil {
		return viewcheckout.ShippingLine{}, fmt.Errorf("checkoutgrpc: set shipping: %w", err)
	}
	return viewcheckout.ShippingLine{SKU: resp.GetSku(), Status: resp.GetShippingStatus()}, nil
}
