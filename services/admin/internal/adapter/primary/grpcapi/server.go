// Package grpcapi is the admin primary adapter: one hm.admin.v1 surface
// proxying checkout, inventory and notifications, plus the admin-owned
// campaigns aggregate (own database).
package grpcapi

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	adminv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/admin/v1"
	checkoutv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/checkout/v1"
	inventoryv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/inventory/v1"
	notificationsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/notifications/v1"
	"github.com/someguy3021/hypermarket-platform/services/admin/internal/domain/campaign"
	"github.com/someguy3021/hypermarket-platform/services/admin/internal/usecase/campaigns"
)

// Clients bundles the downstream contracts the admin surface aggregates.
type Clients struct {
	Checkout      checkoutv1.CheckoutServiceClient
	Inventory     inventoryv1.InventoryServiceClient
	Notifications notificationsv1.NotificationsServiceClient
}

// Server implements adminv1.AdminServiceServer.
type Server struct {
	adminv1.UnimplementedAdminServiceServer
	clients   Clients
	campaigns *campaigns.Service
	timeout   time.Duration
	log       *slog.Logger
}

func NewServer(clients Clients, campaignsSvc *campaigns.Service, timeout time.Duration, log *slog.Logger) *Server {
	return &Server{clients: clients, campaigns: campaignsSvc, timeout: timeout, log: log}
}

func (s *Server) ListOrders(ctx context.Context, req *adminv1.ListOrdersRequest) (*adminv1.ListOrdersResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	resp, err := s.clients.Checkout.ListOrders(ctx, &checkoutv1.ListOrdersRequest{
		UserId:    req.GetUserId(),
		PageSize:  req.GetPageSize(),
		PageToken: req.GetPageToken(),
	})
	if err != nil {
		return nil, s.wrap("list orders", err)
	}
	return &adminv1.ListOrdersResponse{
		Orders:        resp.GetOrders(),
		NextPageToken: resp.GetNextPageToken(),
	}, nil
}

func (s *Server) SetStock(ctx context.Context, req *adminv1.SetStockRequest) (*adminv1.SetStockResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	if _, err := s.clients.Inventory.SetStock(ctx, &inventoryv1.SetStockRequest{
		Sku:       req.GetSku(),
		Available: req.GetAvailable(),
	}); err != nil {
		return nil, s.wrap("set stock", err)
	}
	return &adminv1.SetStockResponse{}, nil
}

func (s *Server) ListNotifications(ctx context.Context, req *adminv1.ListNotificationsRequest) (*adminv1.ListNotificationsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	resp, err := s.clients.Notifications.ListNotifications(ctx, &notificationsv1.ListNotificationsRequest{
		PageSize:  req.GetPageSize(),
		PageToken: req.GetPageToken(),
	})
	if err != nil {
		return nil, s.wrap("list notifications", err)
	}
	return &adminv1.ListNotificationsResponse{
		Notifications: resp.GetNotifications(),
		NextPageToken: resp.GetNextPageToken(),
	}, nil
}

func (s *Server) wrap(op string, err error) error {
	if status.Code(err) == codes.OK {
		return nil
	}
	s.log.Error("admin proxy failed", "op", op, "error", err)
	return status.Error(codes.Unavailable, fmt.Sprintf("%s: upstream unavailable", op))
}

var _ adminv1.AdminServiceServer = (*Server)(nil)

// ---- campaigns ------------------------------------------------------------

func (s *Server) CreateCampaign(ctx context.Context, req *adminv1.CreateCampaignRequest) (*adminv1.CreateCampaignResponse, error) {
	startsAt, endsAt, err := parseWindow(req.GetStartsAt(), req.GetEndsAt())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	c, err := s.campaigns.Create(ctx, req.GetName(), req.GetDiscountPercent(), req.GetSkus(), startsAt, endsAt)
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &adminv1.CreateCampaignResponse{Campaign: toProtoCampaign(c)}, nil
}

func (s *Server) ListCampaigns(ctx context.Context, _ *adminv1.ListCampaignsRequest) (*adminv1.ListCampaignsResponse, error) {
	items, err := s.campaigns.List(ctx)
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := &adminv1.ListCampaignsResponse{Campaigns: make([]*adminv1.Campaign, 0, len(items))}
	for _, c := range items {
		out.Campaigns = append(out.Campaigns, toProtoCampaign(c))
	}
	return out, nil
}

func (s *Server) SetCampaignActive(ctx context.Context, req *adminv1.SetCampaignActiveRequest) (*adminv1.SetCampaignActiveResponse, error) {
	if err := s.campaigns.SetActive(ctx, req.GetCampaignId(), req.GetActive()); err != nil {
		return nil, mapError(s.log, err)
	}
	return &adminv1.SetCampaignActiveResponse{}, nil
}

func (s *Server) DeleteCampaign(ctx context.Context, req *adminv1.DeleteCampaignRequest) (*adminv1.DeleteCampaignResponse, error) {
	if err := s.campaigns.Delete(ctx, req.GetCampaignId()); err != nil {
		return nil, mapError(s.log, err)
	}
	return &adminv1.DeleteCampaignResponse{}, nil
}

func (s *Server) GetActivePromotions(ctx context.Context, req *adminv1.GetActivePromotionsRequest) (*adminv1.GetActivePromotionsResponse, error) {
	promos, err := s.campaigns.ActivePromotions(ctx, req.GetSkus())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := &adminv1.GetActivePromotionsResponse{Promotions: make([]*adminv1.Promotion, 0, len(promos))}
	for _, p := range promos {
		out.Promotions = append(out.Promotions, &adminv1.Promotion{
			Sku: p.SKU, DiscountPercent: p.DiscountPercent, CampaignId: p.CampaignID,
		})
	}
	return out, nil
}

func toProtoCampaign(c campaign.Campaign) *adminv1.Campaign {
	out := &adminv1.Campaign{
		Id:              c.ID,
		Name:            c.Name,
		DiscountPercent: c.DiscountPercent,
		Skus:            c.SKUs,
		Active:          c.Active,
		CreatedAt:       c.CreatedAt.UTC().Format(time.RFC3339),
	}
	if c.StartsAt != nil {
		out.StartsAt = c.StartsAt.UTC().Format(time.RFC3339)
	}
	if c.EndsAt != nil {
		out.EndsAt = c.EndsAt.UTC().Format(time.RFC3339)
	}
	return out
}

func parseWindow(startsAt, endsAt string) (*time.Time, *time.Time, error) {
	parse := func(s string) (*time.Time, error) {
		if s == "" {
			return nil, nil
		}
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, fmt.Errorf("%w: bad RFC3339 timestamp %q", campaigns.ErrInvalidQuery, s)
		}
		return &t, nil
	}
	starts, err := parse(startsAt)
	if err != nil {
		return nil, nil, err
	}
	ends, err := parse(endsAt)
	if err != nil {
		return nil, nil, err
	}
	return starts, ends, nil
}
