package postgres

// Self-serve promo banners (S7): carousel slots merchants buy on the
// storefront home. Impressions are counted per serve, clicks per CTA hit.

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

const bannerCols = `id, merchant_id, title, subtitle, cta_href, color_from, color_to, active, impressions, clicks`

// bannerColsAliased is bannerCols for UPDATE ... RETURNING (its column
// references need the table alias).
const bannerColsAliased = `b.id, b.merchant_id, b.title, b.subtitle, b.cta_href, b.color_from, b.color_to, b.active, b.impressions, b.clicks`

func scanBanner(r rowScanner) (taxonomy.PromoBanner, error) {
	var b taxonomy.PromoBanner
	var id, merchant uuid.UUID
	err := r.Scan(&id, &merchant, &b.Title, &b.Subtitle, &b.CTAHref,
		&b.ColorFrom, &b.ColorTo, &b.Active, &b.Impressions, &b.Clicks)
	if err != nil {
		return taxonomy.PromoBanner{}, err
	}
	b.ID, b.MerchantID = id.String(), merchant.String()
	return b, nil
}

// CreateBanner implements catalog.Repository: one new carousel slot.
func (r *ProductRepository) CreateBanner(ctx context.Context, b taxonomy.PromoBanner) (taxonomy.PromoBanner, error) {
	merchant, err := uuid.Parse(b.MerchantID)
	if err != nil {
		return taxonomy.PromoBanner{}, fmt.Errorf("%w: merchant id must be a UUID", catalog.ErrInvalidQuery)
	}
	row := r.pool.QueryRow(ctx,
		`INSERT INTO promo_banners (merchant_id, title, subtitle, cta_href, color_from, color_to)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING `+bannerCols,
		merchant, b.Title, b.Subtitle, b.CTAHref, b.ColorFrom, b.ColorTo)
	out, scanErr := scanBanner(row)
	if scanErr != nil {
		return taxonomy.PromoBanner{}, fmt.Errorf("create banner: %w", scanErr)
	}
	return out, nil
}

// ListMerchantBanners implements catalog.Repository: the seller's slots
// with their stats (cabinet «Реклама» page).
func (r *ProductRepository) ListMerchantBanners(ctx context.Context, merchantID string) ([]taxonomy.PromoBanner, error) {
	merchant, err := uuid.Parse(merchantID)
	if err != nil {
		return nil, fmt.Errorf("%w: merchant id must be a UUID", catalog.ErrInvalidQuery)
	}
	rows, err := r.pool.Query(ctx,
		`SELECT `+bannerCols+` FROM promo_banners WHERE merchant_id = $1 ORDER BY created_at DESC`, merchant)
	if err != nil {
		return nil, fmt.Errorf("list merchant banners: %w", err)
	}
	defer rows.Close()
	return collectBanners(rows)
}

// ListActiveBanners implements catalog.Repository: the storefront carousel
// feed. One serve counts one impression, in the same statement.
func (r *ProductRepository) ListActiveBanners(ctx context.Context, limit int) ([]taxonomy.PromoBanner, error) {
	rows, err := r.pool.Query(ctx,
		`WITH served AS (
		    SELECT id FROM promo_banners WHERE active ORDER BY created_at DESC LIMIT $1
		 )
		 UPDATE promo_banners b SET impressions = b.impressions + 1
		  WHERE b.id IN (SELECT id FROM served)
		  RETURNING `+bannerColsAliased,
		limit)
	if err != nil {
		return nil, fmt.Errorf("list active banners: %w", err)
	}
	defer rows.Close()
	return collectBanners(rows)
}

// TrackBannerClick implements catalog.Repository: increments the click
// counter and returns the fresh value.
func (r *ProductRepository) TrackBannerClick(ctx context.Context, bannerID string) (int64, error) {
	id, err := uuid.Parse(bannerID)
	if err != nil {
		return 0, fmt.Errorf("%w: banner id must be a UUID", catalog.ErrInvalidQuery)
	}
	var clicks int64
	err = r.pool.QueryRow(ctx,
		`UPDATE promo_banners SET clicks = clicks + 1 WHERE id = $1 RETURNING clicks`, id).Scan(&clicks)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("%w: banner not found", catalog.ErrInvalidQuery)
	}
	if err != nil {
		return 0, fmt.Errorf("track banner click: %w", err)
	}
	return clicks, nil
}

func collectBanners(rows pgx.Rows) ([]taxonomy.PromoBanner, error) {
	items := make([]taxonomy.PromoBanner, 0, 8)
	for rows.Next() {
		b, err := scanBanner(rows)
		if err != nil {
			return nil, fmt.Errorf("scan banner: %w", err)
		}
		items = append(items, b)
	}
	return items, rows.Err()
}
