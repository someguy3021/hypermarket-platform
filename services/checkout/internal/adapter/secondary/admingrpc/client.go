// Package admingrpc implements checkout.PromotionsPort over hm.admin.v1.
package admingrpc

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	adminv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/admin/v1"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

// Client implements checkout.PromotionsPort.
type Client struct {
	admin   adminv1.AdminServiceClient
	timeout time.Duration
}

// New dials the admin service.
func New(addr string, timeout time.Duration) (*grpc.ClientConn, *Client, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), // cluster-internal
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("admingrpc: dial: %w", err)
	}
	return conn, &Client{admin: adminv1.NewAdminServiceClient(conn), timeout: timeout}, nil
}

func (c *Client) GetActivePromotions(ctx context.Context, skus []string) ([]checkout.Promotion, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.admin.GetActivePromotions(ctx, &adminv1.GetActivePromotionsRequest{Skus: skus})
	if err != nil {
		return nil, fmt.Errorf("admingrpc: promotions: %w", err)
	}
	out := make([]checkout.Promotion, 0, len(resp.GetPromotions()))
	for _, p := range resp.GetPromotions() {
		out = append(out, checkout.Promotion{
			SKU:             p.GetSku(),
			DiscountPercent: p.GetDiscountPercent(),
			CampaignID:      p.GetCampaignId(),
		})
	}
	return out, nil
}

var _ checkout.PromotionsPort = (*Client)(nil)
