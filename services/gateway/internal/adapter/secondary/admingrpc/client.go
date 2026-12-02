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

// Promo is one resolved active SKU discount for display purposes.
type Promo struct {
	SKU             string
	DiscountPercent int32
	CampaignID      string
}

// GetActivePromotions resolves active discounts for the given SKUs.
func (c *Client) GetActivePromotions(ctx context.Context, skus []string) ([]Promo, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.admin.GetActivePromotions(ctx, &adminv1.GetActivePromotionsRequest{Skus: skus})
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]Promo, 0, len(resp.GetPromotions()))
	for _, p := range resp.GetPromotions() {
		out = append(out, Promo{SKU: p.GetSku(), DiscountPercent: p.GetDiscountPercent(), CampaignID: p.GetCampaignId()})
	}
	return out, nil
}

// CreateCampaign creates an (inactive) campaign.
func (c *Client) CreateCampaign(ctx context.Context, name string, discount int32, skus []string, startsAt, endsAt string) (*adminv1.Campaign, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.admin.CreateCampaign(ctx, &adminv1.CreateCampaignRequest{
		Name: name, DiscountPercent: discount, Skus: skus, StartsAt: startsAt, EndsAt: endsAt,
	})
	if err != nil {
		return nil, wrap(err)
	}
	return resp.GetCampaign(), nil
}

// ListCampaigns returns all campaigns.
func (c *Client) ListCampaigns(ctx context.Context) ([]*adminv1.Campaign, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.admin.ListCampaigns(ctx, &adminv1.ListCampaignsRequest{})
	if err != nil {
		return nil, wrap(err)
	}
	return resp.GetCampaigns(), nil
}

// SetCampaignActive toggles a campaign.
func (c *Client) SetCampaignActive(ctx context.Context, id string, active bool) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if _, err := c.admin.SetCampaignActive(ctx, &adminv1.SetCampaignActiveRequest{CampaignId: id, Active: active}); err != nil {
		return wrap(err)
	}
	return nil
}

// DeleteCampaign removes a campaign.
func (c *Client) DeleteCampaign(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if _, err := c.admin.DeleteCampaign(ctx, &adminv1.DeleteCampaignRequest{CampaignId: id}); err != nil {
		return wrap(err)
	}
	return nil
}
