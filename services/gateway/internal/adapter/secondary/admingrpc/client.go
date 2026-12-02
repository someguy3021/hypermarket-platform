// Package admingrpc is the gateway's proxy client for hm.admin.v1.
package admingrpc

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"

	adminv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/admin/v1"
)

// Client proxies the admin service; responses are proto messages (the
// handler layer marshals them with protojson).
type Client struct {
	admin   adminv1.AdminServiceClient
	timeout time.Duration
}

func New(conn *grpc.ClientConn, timeout time.Duration) *Client {
	return &Client{admin: adminv1.NewAdminServiceClient(conn), timeout: timeout}
}

func (c *Client) ListOrders(ctx context.Context, userID, cursor string, limit int32) (*adminv1.ListOrdersResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.admin.ListOrders(ctx, &adminv1.ListOrdersRequest{
		UserId: userID, PageSize: limit, PageToken: cursor,
	})
	if err != nil {
		return nil, wrap(err)
	}
	return resp, nil
}

func (c *Client) SetStock(ctx context.Context, sku string, available int32) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if _, err := c.admin.SetStock(ctx, &adminv1.SetStockRequest{Sku: sku, Available: available}); err != nil {
		return wrap(err)
	}
	return nil
}

func (c *Client) ListNotifications(ctx context.Context, cursor string, limit int32) (*adminv1.ListNotificationsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.admin.ListNotifications(ctx, &adminv1.ListNotificationsRequest{
		PageSize: limit, PageToken: cursor,
	})
	if err != nil {
		return nil, wrap(err)
	}
	return resp, nil
}

func wrap(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("admingrpc: %w", err)
}
