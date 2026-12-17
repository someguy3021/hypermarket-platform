// Package cartgrpc implements viewcart.CartPort over hm.cart.v1.
package cartgrpc

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cartv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/cart/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcart"
)

// Client implements viewcart.CartPort. Mutations re-read the cart so every
// response shape comes from a single source (GetCart).
type Client struct {
	cart    cartv1.CartServiceClient
	timeout time.Duration
}

func New(conn *grpc.ClientConn, timeout time.Duration) *Client {
	return &Client{cart: cartv1.NewCartServiceClient(conn), timeout: timeout}
}

func (c *Client) AddItem(ctx context.Context, sessionID, userID, sku string, quantity int32) (view.Cart, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	_, err := c.cart.AddItem(ctx, &cartv1.AddItemRequest{
		SessionId: sessionID, UserId: userID, Sku: sku, Quantity: quantity,
	})
	if err != nil {
		return view.Cart{}, translate(err)
	}
	return c.Get(ctx, sessionID, userID)
}

func (c *Client) Get(ctx context.Context, sessionID, userID string) (view.Cart, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.cart.GetCart(ctx, &cartv1.GetCartRequest{SessionId: sessionID, UserId: userID})
	if err != nil {
		return view.Cart{}, translate(err)
	}
	return toView(resp.GetCart()), nil
}

func (c *Client) RemoveItem(ctx context.Context, sessionID, userID, sku string) (view.Cart, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if _, err := c.cart.RemoveItem(ctx, &cartv1.RemoveItemRequest{SessionId: sessionID, UserId: userID, Sku: sku}); err != nil {
		return view.Cart{}, translate(err)
	}
	return c.Get(ctx, sessionID, userID)
}

func (c *Client) Clear(ctx context.Context, sessionID, userID string) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if _, err := c.cart.ClearCart(ctx, &cartv1.ClearCartRequest{SessionId: sessionID, UserId: userID}); err != nil {
		return translate(err)
	}
	return nil
}

// Merge flows the guest cart into the user's cart (login flow).
func (c *Client) Merge(ctx context.Context, sessionID, userID string) (view.Cart, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.cart.MergeCart(ctx, &cartv1.MergeCartRequest{SessionId: sessionID, UserId: userID})
	if err != nil {
		return view.Cart{}, translate(err)
	}
	return toView(resp.GetCart()), nil
}

func translate(err error) error {
	switch status.Code(err) {
	case codes.InvalidArgument:
		return fmt.Errorf("%w: %v", viewcart.ErrInvalidQuery, status.Convert(err).Message())
	case codes.OK:
		return nil
	default:
		return fmt.Errorf("cartgrpc: %w", err)
	}
}

func toView(c *cartv1.Cart) view.Cart {
	out := view.Cart{Items: make([]view.CartItem, 0, len(c.GetItems()))}
	for _, it := range c.GetItems() {
		out.Items = append(out.Items, view.CartItem{SKU: it.GetSku(), Quantity: it.GetQuantity()})
	}
	return out
}

var _ viewcart.CartPort = (*Client)(nil)

// SetQuantity sets an exact line quantity in the owner's cart (0 removes).
func (c *Client) SetQuantity(ctx context.Context, sessionID, userID, sku string, quantity int32) (view.Cart, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	_, err := c.cart.SetItemQuantity(ctx, &cartv1.SetItemQuantityRequest{
		SessionId: sessionID,
		UserId:    userID,
		Sku:       sku,
		Quantity:  quantity,
	})
	if err != nil {
		return view.Cart{}, fmt.Errorf("cartgrpc: set quantity: %w", err)
	}
	// The mutation response is empty; read the cart back for the UI.
	return c.Get(ctx, sessionID, userID)
}
