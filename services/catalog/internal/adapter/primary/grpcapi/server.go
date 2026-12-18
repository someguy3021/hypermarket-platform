// Package grpcapi is the catalog's primary adapter: it exposes the use cases
// over the hm.catalog.v1 gRPC contract and maps domain errors onto gRPC
// status codes. Transport details never leak into the use case layer.
package grpcapi

import (
	"context"
	"log/slog"

	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

// Server implements catalogv1.CatalogServiceServer.
type Server struct {
	catalogv1.UnimplementedCatalogServiceServer
	svc *catalog.Service
	log *slog.Logger
}

func NewServer(svc *catalog.Service, log *slog.Logger) *Server {
	return &Server{svc: svc, log: log}
}

func (s *Server) ListProducts(ctx context.Context, req *catalogv1.ListProductsRequest) (*catalogv1.ListProductsResponse, error) {
	page, err := s.svc.List(ctx, catalog.ListQuery{
		Category: req.GetCategory(),
		Cursor:   req.GetPageToken(),
		Limit:    int(req.GetPageSize()),
	})
	if err != nil {
		return nil, mapError(s.log, err)
	}
	items := make([]*catalogv1.Product, 0, len(page.Items))
	for _, p := range page.Items {
		items = append(items, toProtoProduct(p))
	}
	return &catalogv1.ListProductsResponse{
		Products:      items,
		NextPageToken: page.NextCursor,
	}, nil
}

func (s *Server) GetProduct(ctx context.Context, req *catalogv1.GetProductRequest) (*catalogv1.GetProductResponse, error) {
	p, err := s.svc.Get(ctx, req.GetId())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &catalogv1.GetProductResponse{Product: toProtoProduct(p)}, nil
}

// GetSimilar serves nearest-neighbour products by embedding distance.
func (s *Server) GetSimilar(ctx context.Context, req *catalogv1.GetSimilarRequest) (*catalogv1.GetSimilarResponse, error) {
	items, err := s.svc.Similar(ctx, req.GetId(), int(req.GetPageSize()))
	if err != nil {
		return nil, mapError(s.log, err)
	}
	products := make([]*catalogv1.Product, 0, len(items))
	for _, p := range items {
		products = append(products, toProtoProduct(p))
	}
	return &catalogv1.GetSimilarResponse{Products: products}, nil
}

// GetProductsBySkus is the checkout saga's batch price lookup: only the
// SKUs that exist come back (the caller treats missing ones as invalid).
// GetMerchantByUser resolves (and on first use claims) the seller's
// merchant — the cabinet identity for the seller platform.
func (s *Server) GetMerchantByUser(ctx context.Context, req *catalogv1.GetMerchantByUserRequest) (*catalogv1.GetMerchantByUserResponse, error) {
	m, err := s.svc.GetMyMerchant(ctx, req.GetUserId())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &catalogv1.GetMerchantByUserResponse{Merchant: &catalogv1.Merchant{
		Id:          m.ID,
		Slug:        m.Slug,
		Title:       m.Title,
		Description: m.Description,
		Status:      m.Status,
	}}, nil
}

func (s *Server) GetProductsBySkus(ctx context.Context, req *catalogv1.GetProductsBySkusRequest) (*catalogv1.GetProductsBySkusResponse, error) {
	items, err := s.svc.GetBySkus(ctx, req.GetSkus())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	products := make([]*catalogv1.Product, 0, len(items))
	for _, p := range items {
		products = append(products, toProtoProduct(p))
	}
	return &catalogv1.GetProductsBySkusResponse{Products: products}, nil
}
