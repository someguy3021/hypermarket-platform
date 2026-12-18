// Package cataloggrpc implements checkout.CatalogPort over hm.catalog.v1.
package cataloggrpc

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"

	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/domain/order"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

// Client implements checkout.CatalogPort.
type Client struct {
	catalog catalogv1.CatalogServiceClient
	timeout time.Duration
}

func New(conn *grpc.ClientConn, timeout time.Duration) *Client {
	return &Client{catalog: catalogv1.NewCatalogServiceClient(conn), timeout: timeout}
}

func (c *Client) GetProductsBySkus(ctx context.Context, skus []string) ([]checkout.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.GetProductsBySkus(ctx, &catalogv1.GetProductsBySkusRequest{Skus: skus})
	if err != nil {
		return nil, fmt.Errorf("cataloggrpc: batch get: %w", err)
	}
	out := make([]checkout.Product, 0, len(resp.GetProducts()))
	for _, p := range resp.GetProducts() {
		price := p.GetPrice()
		out = append(out, checkout.Product{
			SKU:        p.GetSku(),
			Title:      p.GetTitle(),
			MerchantID: p.GetMerchantId(),
			Price:      order.Money{MinorUnits: price.GetMinorUnits(), Currency: price.GetCurrencyCode()},
		})
	}
	return out, nil
}

var _ checkout.CatalogPort = (*Client)(nil)
