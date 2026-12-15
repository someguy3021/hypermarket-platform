// Package cartgrpc is the assistant's secondary adapter for the cart
// service: the add_to_cart tool writes into the session cart over
// hm.cart.v1. The chat session id doubles as the cart session id on the
// storefront, so the tool writes into the cart the user already sees.
package cartgrpc

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"

	cartv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/cart/v1"
	usecase "github.com/someguy3021/hypermarket-platform/services/assistant/internal/usecase/assistant"
)

// Client implements usecase.CartPort.
type Client struct {
	conn *grpc.ClientConn
	cart cartv1.CartServiceClient
}

// New dials the cart service.
func New(addr string, timeout time.Duration) (*Client, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), // cluster-internal traffic
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("cartgrpc: dial: %w", err)
	}
	return &Client{conn: conn, cart: cartv1.NewCartServiceClient(conn)}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

// AddItem implements usecase.CartPort.
func (c *Client) AddItem(ctx context.Context, sessionID, sku string, quantity int32) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	_, err := c.cart.AddItem(ctx, &cartv1.AddItemRequest{
		SessionId: sessionID,
		Sku:       sku,
		Quantity:  quantity,
	})
	if err != nil {
		return fmt.Errorf("cartgrpc: add item: %w", err)
	}
	return nil
}

var _ usecase.CartPort = (*Client)(nil)
