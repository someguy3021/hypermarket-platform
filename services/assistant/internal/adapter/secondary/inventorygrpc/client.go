// Package inventorygrpc is the assistant's secondary adapter for the
// inventory service: per-SKU stock lookups over hm.inventory.v1.
package inventorygrpc

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"

	inventoryv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/inventory/v1"
	usecase "github.com/someguy3021/hypermarket-platform/services/assistant/internal/usecase/assistant"
)

// Client implements usecase.InventoryPort.
type Client struct {
	conn      *grpc.ClientConn
	inventory inventoryv1.InventoryServiceClient
	timeout   time.Duration
}

// New dials the inventory service.
func New(addr string, timeout time.Duration) (*Client, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), // cluster-internal traffic
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("inventorygrpc: dial: %w", err)
	}
	return &Client{conn: conn, inventory: inventoryv1.NewInventoryServiceClient(conn), timeout: timeout}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

// Stock implements usecase.InventoryPort; nil, nil when the SKU is unknown.
func (c *Client) Stock(ctx context.Context, sku string) (*int32, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.inventory.GetStock(ctx, &inventoryv1.GetStockRequest{Sku: sku})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("inventorygrpc: stock: %w", err)
	}
	if resp.GetStock() == nil {
		return nil, nil
	}
	available := resp.GetStock().GetAvailable()
	return &available, nil
}

var _ usecase.InventoryPort = (*Client)(nil)
