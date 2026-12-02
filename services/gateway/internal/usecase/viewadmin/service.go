// Package viewadmin is the gateway's application layer for the admin
// surface: a thin port to hm.admin.v1 so primary adapters never import
// secondary clients directly (clean dependency rule).
package viewadmin

import (
	"context"
	"errors"

	adminv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/admin/v1"
)

// ErrInvalidQuery signals malformed admin requests.
var ErrInvalidQuery = errors.New("viewadmin: invalid query")

// AdminPort is the driven port to the admin service. Signatures speak the
// hm.admin.v1 contract types (the gateway's DTO vocabulary).
type AdminPort interface {
	ListOrders(ctx context.Context, userID, cursor string, limit int32) (*adminv1.ListOrdersResponse, error)
	SetStock(ctx context.Context, sku string, available int32) error
	ListNotifications(ctx context.Context, cursor string, limit int32) (*adminv1.ListNotificationsResponse, error)
	CreateCampaign(ctx context.Context, name string, discountPercent int32, skus []string, startsAt, endsAt string) (*adminv1.Campaign, error)
	ListCampaigns(ctx context.Context) ([]*adminv1.Campaign, error)
	SetCampaignActive(ctx context.Context, id string, active bool) error
	DeleteCampaign(ctx context.Context, id string) error
	GetActivePromotions(ctx context.Context, skus []string) ([]*adminv1.Promotion, error)
}

// Service proxies admin reads/writes for the gateway handlers.
type Service struct {
	admin AdminPort
}

func NewService(admin AdminPort) *Service {
	return &Service{admin: admin}
}

func clampLimit(limit int32) int32 {
	if limit <= 0 {
		return 20
	}
	if limit > 100 {
		return 100
	}
	return limit
}

func (s *Service) ListOrders(ctx context.Context, userID, cursor string, limit int32) (*adminv1.ListOrdersResponse, error) {
	return s.admin.ListOrders(ctx, userID, cursor, clampLimit(limit))
}

func (s *Service) SetStock(ctx context.Context, sku string, available int32) error {
	if sku == "" {
		return errors.New("sku is required")
	}
	return s.admin.SetStock(ctx, sku, available)
}

func (s *Service) ListNotifications(ctx context.Context, cursor string, limit int32) (*adminv1.ListNotificationsResponse, error) {
	return s.admin.ListNotifications(ctx, cursor, clampLimit(limit))
}

func (s *Service) CreateCampaign(ctx context.Context, name string, discountPercent int32, skus []string, startsAt, endsAt string) (*adminv1.Campaign, error) {
	if name == "" || len(skus) == 0 {
		return nil, errors.New("name and skus are required")
	}
	return s.admin.CreateCampaign(ctx, name, discountPercent, skus, startsAt, endsAt)
}

func (s *Service) ListCampaigns(ctx context.Context) ([]*adminv1.Campaign, error) {
	return s.admin.ListCampaigns(ctx)
}

func (s *Service) SetCampaignActive(ctx context.Context, id string, active bool) error {
	if id == "" {
		return errors.New("campaign id is required")
	}
	return s.admin.SetCampaignActive(ctx, id, active)
}

func (s *Service) DeleteCampaign(ctx context.Context, id string) error {
	if id == "" {
		return errors.New("campaign id is required")
	}
	return s.admin.DeleteCampaign(ctx, id)
}

func (s *Service) GetActivePromotions(ctx context.Context, skus []string) ([]*adminv1.Promotion, error) {
	if len(skus) == 0 {
		return nil, nil
	}
	return s.admin.GetActivePromotions(ctx, skus)
}
