// Package inventorygrpc implements checkout.InventoryPort over
// hm.inventory.v1. Insufficient stock travels as a domain outcome; transport
// failures are errors.
package inventorygrpc

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"

	inventoryv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/inventory/v1"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/domain/order"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

// Client implements checkout.InventoryPort.
type Client struct {
	inventory inventoryv1.InventoryServiceClient
	timeout   time.Duration
}

func New(conn *grpc.ClientConn, timeout time.Duration) *Client {
	return &Client{inventory: inventoryv1.NewInventoryServiceClient(conn), timeout: timeout}
}

func (c *Client) Reserve(ctx context.Context, orderID string, items []order.ItemQuantity) (string, []order.Insufficient, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	lines := make([]*inventoryv1.ItemQuantity, len(items))
	for i, it := range items {
		lines[i] = &inventoryv1.ItemQuantity{Sku: it.SKU, Quantity: it.Quantity}
	}
	resp, err := c.inventory.ReserveItems(ctx, &inventoryv1.ReserveItemsRequest{
		OrderId: orderID,
		Items:   lines,
	})
	if err != nil {
		return "", nil, fmt.Errorf("inventorygrpc: reserve: %w", err)
	}
	if len(resp.GetInsufficient()) > 0 {
		insufficient := make([]order.Insufficient, 0, len(resp.GetInsufficient()))
		for _, ins := range resp.GetInsufficient() {
			insufficient = append(insufficient, order.Insufficient{
				SKU:       ins.GetSku(),
				Requested: ins.GetRequested(),
				Available: ins.GetAvailable(),
			})
		}
		return "", insufficient, nil
	}
	return resp.GetReservationId(), nil, nil
}

func (c *Client) Release(ctx context.Context, orderID string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.inventory.ReleaseItems(ctx, &inventoryv1.ReleaseItemsRequest{OrderId: orderID})
	if err != nil {
		return false, fmt.Errorf("inventorygrpc: release: %w", err)
	}
	return resp.GetReleased(), nil
}

var _ checkout.InventoryPort = (*Client)(nil)
