// Package postgres is the admin secondary adapter: campaign storage and
// the promotions read path (DISTINCT ON: latest campaign wins per SKU).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/admin/internal/domain/campaign"
	"github.com/someguy3021/hypermarket-platform/services/admin/internal/usecase/campaigns"
)

// CampaignRepository implements campaigns.Repository.
type CampaignRepository struct {
	pool *pgxpool.Pool
}

func NewCampaignRepository(pool *pgxpool.Pool) *CampaignRepository {
	return &CampaignRepository{pool: pool}
}

const campaignColumns = `id, name, discount_percent, skus, active, starts_at, ends_at, created_at`

func (r *CampaignRepository) Create(ctx context.Context, c campaign.Campaign) (campaign.Campaign, error) {
	row := r.pool.QueryRow(ctx,
		`INSERT INTO campaigns (name, discount_percent, skus, active, starts_at, ends_at)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING `+campaignColumns,
		c.Name, c.DiscountPercent, c.SKUs, c.Active, c.StartsAt, c.EndsAt)
	return scanCampaign(row)
}

func (r *CampaignRepository) List(ctx context.Context) ([]campaign.Campaign, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+campaignColumns+` FROM campaigns ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list campaigns: %w", err)
	}
	defer rows.Close()
	out := make([]campaign.Campaign, 0, 8)
	for rows.Next() {
		c, err := scanCampaign(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *CampaignRepository) SetActive(ctx context.Context, id string, active bool) error {
	uid, err := uuid.Parse(id)
	if err != nil {
		return campaign.ErrNotFound
	}
	tag, err := r.pool.Exec(ctx,
		`UPDATE campaigns SET active = $2 WHERE id = $1`, uid, active)
	if err != nil {
		return fmt.Errorf("set campaign active: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return campaign.ErrNotFound
	}
	return nil
}

func (r *CampaignRepository) Delete(ctx context.Context, id string) error {
	uid, err := uuid.Parse(id)
	if err != nil {
		return campaign.ErrNotFound
	}
	tag, err := r.pool.Exec(ctx, `DELETE FROM campaigns WHERE id = $1`, uid)
	if err != nil {
		return fmt.Errorf("delete campaign: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return campaign.ErrNotFound
	}
	return nil
}

func (r *CampaignRepository) Get(ctx context.Context, id string) (campaign.Campaign, error) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return campaign.Campaign{}, campaign.ErrNotFound
	}
	row := r.pool.QueryRow(ctx,
		`SELECT `+campaignColumns+` FROM campaigns WHERE id = $1`, uid)
	c, err := scanCampaign(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return campaign.Campaign{}, campaign.ErrNotFound
	}
	return c, err
}

// ActivePromotions: the latest created active campaign per SKU whose window
// covers now.
func (r *CampaignRepository) ActivePromotions(ctx context.Context, skus []string, now time.Time) ([]campaigns.Promotion, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT DISTINCT ON (sku) sku, discount_percent, id
		 FROM campaigns, unnest(skus) AS sku
		 WHERE active = true
		   AND (starts_at IS NULL OR starts_at <= $1)
		   AND (ends_at   IS NULL OR ends_at   >= $1)
		   AND sku = ANY($2)
		 ORDER BY sku, created_at DESC`, now, skus)
	if err != nil {
		return nil, fmt.Errorf("active promotions: %w", err)
	}
	defer rows.Close()

	out := make([]campaigns.Promotion, 0, len(skus))
	for rows.Next() {
		var p campaigns.Promotion
		var cid uuid.UUID
		if err := rows.Scan(&p.SKU, &p.DiscountPercent, &cid); err != nil {
			return nil, fmt.Errorf("scan promotion: %w", err)
		}
		p.CampaignID = cid.String()
		out = append(out, p)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCampaign(r rowScanner) (campaign.Campaign, error) {
	var (
		c      campaign.Campaign
		id     uuid.UUID
		starts *time.Time
		ends   *time.Time
	)
	if err := r.Scan(&id, &c.Name, &c.DiscountPercent, &c.SKUs, &c.Active, &starts, &ends, &c.CreatedAt); err != nil {
		return campaign.Campaign{}, err
	}
	c.ID = id.String()
	c.StartsAt, c.EndsAt = starts, ends
	return c, nil
}

var _ campaigns.Repository = (*CampaignRepository)(nil)
