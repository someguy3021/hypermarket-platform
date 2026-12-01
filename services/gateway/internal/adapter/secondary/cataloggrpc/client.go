// Package cataloggrpc is the gateway's secondary adapter for the catalog
// service: it speaks hm.catalog.v1 over gRPC, enforces per-call timeouts and
// translates proto responses into storefront views.
package cataloggrpc

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"

	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
)

// Client implements viewcatalog.CatalogPort.
type Client struct {
	conn    *grpc.ClientConn
	catalog catalogv1.CatalogServiceClient
	timeout time.Duration
}

// New dials the catalog service. grpc.NewClient is lazy; the first call
// surfaces connection errors (the gateway degrades on those).
func New(addr string, timeout time.Duration) (*Client, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), // cluster-internal traffic
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("cataloggrpc: dial: %w", err)
	}
	return &Client{
		conn:    conn,
		catalog: catalogv1.NewCatalogServiceClient(conn),
		timeout: timeout,
	}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) ListProducts(ctx context.Context, q viewcatalog.Query) (viewcatalog.Page, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.ListProducts(ctx, &catalogv1.ListProductsRequest{
		PageSize:  int32(q.Limit),
		PageToken: q.Cursor,
		Category:  q.Category,
	})
	if err != nil {
		return viewcatalog.Page{}, fmt.Errorf("cataloggrpc: list: %w", err)
	}
	items := make([]view.Product, 0, len(resp.GetProducts()))
	for _, p := range resp.GetProducts() {
		items = append(items, toView(p))
	}
	return viewcatalog.Page{Items: items, NextCursor: resp.GetNextPageToken()}, nil
}

func (c *Client) GetProduct(ctx context.Context, id string) (view.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.catalog.GetProduct(ctx, &catalogv1.GetProductRequest{Id: id})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return view.Product{}, view.ErrNotFound
		}
		return view.Product{}, fmt.Errorf("cataloggrpc: get: %w", err)
	}
	return toView(resp.GetProduct()), nil
}

func toView(p *catalogv1.Product) view.Product {
	if p == nil {
		return view.Product{}
	}
	m := p.GetPrice()
	return view.Product{
		ID:          p.GetId(),
		SKU:         p.GetSku(),
		Title:       p.GetTitle(),
		Description: p.GetDescription(),
		Brand:       p.GetBrand(),
		Category:    p.GetCategory(),
		Price:       view.Money{MinorUnits: m.GetMinorUnits(), Currency: m.GetCurrencyCode()},
		ImageURL:    p.GetImageUrl(),
	}
}

var _ viewcatalog.CatalogPort = (*Client)(nil)
