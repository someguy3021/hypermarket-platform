// Package grpcapi is the catalog's primary adapter: it exposes the use cases
// over the hm.catalog.v1 gRPC contract and maps domain errors onto gRPC
// status codes. Transport details never leak into the use case layer.
package grpcapi

import (
	"context"
	"log/slog"

	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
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
		Category:   req.GetCategory(),
		Cursor:     req.GetPageToken(),
		Limit:      int(req.GetPageSize()),
		BoostFirst: req.GetBoostFirst(),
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
// CreateProduct inserts a merchant-owned card (seller cabinet S3).
func (s *Server) CreateProduct(ctx context.Context, req *catalogv1.CreateProductRequest) (*catalogv1.CreateProductResponse, error) {
	price := req.GetPrice()
	p, err := s.svc.CreateProduct(ctx, product.Product{
		SKU:         req.GetSku(),
		Title:       req.GetTitle(),
		Description: req.GetDescription(),
		Brand:       req.GetBrand(),
		Category:    req.GetCategory(),
		ImageURL:    req.GetImageUrl(),
		Price:       product.Money{MinorUnits: price.GetMinorUnits(), Currency: price.GetCurrencyCode()},
		MerchantID:  req.GetMerchantId(),
	})
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &catalogv1.CreateProductResponse{Product: toProtoProduct(p)}, nil
}

// UpdateProduct patches one merchant-owned card.
func (s *Server) UpdateProduct(ctx context.Context, req *catalogv1.UpdateProductRequest) (*catalogv1.UpdateProductResponse, error) {
	price := req.GetPrice()
	p, err := s.svc.UpdateProduct(ctx, product.Product{
		ID:          req.GetId(),
		Title:       req.GetTitle(),
		Description: req.GetDescription(),
		Price:       product.Money{MinorUnits: price.GetMinorUnits(), Currency: price.GetCurrencyCode()},
		MerchantID:  req.GetMerchantId(),
	})
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &catalogv1.UpdateProductResponse{Product: toProtoProduct(p)}, nil
}

// ListMerchantProducts serves the cabinet products list.
func (s *Server) ListMerchantProducts(ctx context.Context, req *catalogv1.ListMerchantProductsRequest) (*catalogv1.ListMerchantProductsResponse, error) {
	page, err := s.svc.SellerProducts(ctx, catalog.ListQuery{
		MerchantID: req.GetMerchantId(),
		Cursor:     req.GetPageToken(),
		Limit:      int(req.GetPageSize()),
	})
	if err != nil {
		return nil, mapError(s.log, err)
	}
	items := make([]*catalogv1.Product, 0, len(page.Items))
	for _, p := range page.Items {
		items = append(items, toProtoProduct(p))
	}
	return &catalogv1.ListMerchantProductsResponse{
		Products:      items,
		NextPageToken: page.NextCursor,
	}, nil
}

func (s *Server) CreateBanner(ctx context.Context, req *catalogv1.CreateBannerRequest) (*catalogv1.CreateBannerResponse, error) {
	b, err := s.svc.CreateBanner(ctx, taxonomy.PromoBanner{
		MerchantID: req.GetMerchantId(),
		Title:      req.GetTitle(),
		Subtitle:   req.GetSubtitle(),
		CTAHref:    req.GetCtaHref(),
		ColorFrom:  req.GetColorFrom(),
		ColorTo:    req.GetColorTo(),
	})
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &catalogv1.CreateBannerResponse{Banner: toProtoBanner(b)}, nil
}

func (s *Server) ListMerchantBanners(ctx context.Context, req *catalogv1.ListMerchantBannersRequest) (*catalogv1.ListMerchantBannersResponse, error) {
	items, err := s.svc.ListMerchantBanners(ctx, req.GetMerchantId())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := &catalogv1.ListMerchantBannersResponse{}
	for _, b := range items {
		out.Banners = append(out.Banners, toProtoBanner(b))
	}
	return out, nil
}

func (s *Server) ListActiveBanners(ctx context.Context, req *catalogv1.ListActiveBannersRequest) (*catalogv1.ListActiveBannersResponse, error) {
	items, err := s.svc.ListActiveBanners(ctx, int(req.GetLimit()))
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := &catalogv1.ListActiveBannersResponse{}
	for _, b := range items {
		out.Banners = append(out.Banners, toProtoBanner(b))
	}
	return out, nil
}

func (s *Server) TrackBannerClick(ctx context.Context, req *catalogv1.TrackBannerClickRequest) (*catalogv1.TrackBannerClickResponse, error) {
	clicks, err := s.svc.TrackBannerClick(ctx, req.GetBannerId())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &catalogv1.TrackBannerClickResponse{Clicks: clicks}, nil
}

func (s *Server) BoostProduct(ctx context.Context, req *catalogv1.BoostProductRequest) (*catalogv1.BoostProductResponse, error) {
	p, err := s.svc.BoostProduct(ctx, req.GetProductId(), req.GetMerchantId(), int(req.GetDays()))
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &catalogv1.BoostProductResponse{Product: toProtoProduct(p)}, nil
}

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
