// Package campaigns is the admin application layer: campaign CRUD and the
// read path (active promotions per SKU) that checkout and the gateway use.
package campaigns

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/someguy3021/hypermarket-platform/services/admin/internal/domain/campaign"
)

// ErrInvalidQuery signals malformed campaign input.
var ErrInvalidQuery = errors.New("campaigns: invalid query")

// Promotion is one active SKU discount (latest campaign wins).
type Promotion struct {
	SKU             string
	DiscountPercent int32
	CampaignID      string
}

// Repository is the driven port.
type Repository interface {
	Create(ctx context.Context, c campaign.Campaign) (campaign.Campaign, error)
	List(ctx context.Context) ([]campaign.Campaign, error)
	SetActive(ctx context.Context, id string, active bool) error
	Delete(ctx context.Context, id string) error
	Get(ctx context.Context, id string) (campaign.Campaign, error)
	// ActivePromotions returns at most one promotion per requested SKU.
	ActivePromotions(ctx context.Context, skus []string, now time.Time) ([]Promotion, error)
}

// Service orchestrates campaigns use cases.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Create validates and persists a new campaign (created inactive; the admin
// activates it explicitly — no accidental live discounts).
func (s *Service) Create(ctx context.Context, name string, discountPercent int32, skus []string, startsAt, endsAt *time.Time) (campaign.Campaign, error) {
	if err := campaign.Validate(name, discountPercent, skus, startsAt, endsAt); err != nil {
		return campaign.Campaign{}, fmt.Errorf("%w: %v", ErrInvalidQuery, err)
	}
	return s.repo.Create(ctx, campaign.Campaign{
		Name:            name,
		DiscountPercent: discountPercent,
		SKUs:            skus,
		Active:          false,
		StartsAt:        startsAt,
		EndsAt:          endsAt,
	})
}

// List returns all campaigns, newest first.
func (s *Service) List(ctx context.Context) ([]campaign.Campaign, error) {
	return s.repo.List(ctx)
}

// SetActive toggles the campaign.
func (s *Service) SetActive(ctx context.Context, id string, active bool) error {
	if _, err := uuid.Parse(id); err != nil {
		return fmt.Errorf("%w: campaign_id must be a UUID", ErrInvalidQuery)
	}
	return s.repo.SetActive(ctx, id, active)
}

// Delete removes a campaign.
func (s *Service) Delete(ctx context.Context, id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return fmt.Errorf("%w: campaign_id must be a UUID", ErrInvalidQuery)
	}
	return s.repo.Delete(ctx, id)
}

// Get returns one campaign.
func (s *Service) Get(ctx context.Context, id string) (campaign.Campaign, error) {
	if _, err := uuid.Parse(id); err != nil {
		return campaign.Campaign{}, fmt.Errorf("%w: campaign_id must be a UUID", ErrInvalidQuery)
	}
	return s.repo.Get(ctx, id)
}

// ActivePromotions resolves the discount percent per requested SKU.
func (s *Service) ActivePromotions(ctx context.Context, skus []string) ([]Promotion, error) {
	if len(skus) == 0 {
		return nil, fmt.Errorf("%w: skus are required", ErrInvalidQuery)
	}
	return s.repo.ActivePromotions(ctx, skus, time.Now())
}
