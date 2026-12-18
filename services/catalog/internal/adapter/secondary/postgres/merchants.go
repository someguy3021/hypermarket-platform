package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
)

const merchantCols = `id, slug, title, description, status, user_id`

func scanMerchant(r rowScanner) (taxonomy.Merchant, error) {
	var m taxonomy.Merchant
	err := r.Scan(&m.ID, &m.Slug, &m.Title, &m.Description, &m.Status, &m.UserID)
	return m, err
}

// GetMerchantByUser implements catalog.Repository: resolves the merchant
// owned by the platform user. Demo onboarding claim — on the seller's very
// first cabinet visit an unclaimed demo merchant is assigned; when none is
// free the official Hypermarket store is returned (the seller manages the
// official store until a dedicated onboarding flow exists).
func (r *ProductRepository) GetMerchantByUser(ctx context.Context, userID string) (taxonomy.Merchant, error) {
	const cols = merchantCols

	row := r.pool.QueryRow(ctx,
		`SELECT `+cols+` FROM merchants WHERE user_id = $1 LIMIT 1`, userID)
	m, err := scanMerchant(row)
	if err == nil {
		return m, nil
	}
	if err != pgx.ErrNoRows {
		return taxonomy.Merchant{}, fmt.Errorf("merchant by user: %w", err)
	}

	// Claim: first unclaimed non-official merchant, else the official store.
	tag, claimErr := r.pool.Exec(ctx,
		`UPDATE merchants SET user_id = $1
		  WHERE id = (
		    SELECT id FROM merchants
		     WHERE user_id = '' AND slug <> 'hypermarket'
		     ORDER BY created_at
		     LIMIT 1
		     FOR UPDATE SKIP LOCKED
		  )`, userID)
	_ = tag
	if claimErr != nil {
		return taxonomy.Merchant{}, fmt.Errorf("merchant claim: %w", claimErr)
	}

	row = r.pool.QueryRow(ctx,
		`SELECT `+cols+` FROM merchants WHERE user_id = $1 LIMIT 1`, userID)
	m, err = scanMerchant(row)
	if err == nil {
		return m, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return taxonomy.Merchant{}, fmt.Errorf("merchant by user after claim: %w", err)
	}
	// Nothing unclaimed (fresh platforms): the seller manages the official
	// store — a pragmatic onboarding claim until a dedicated flow exists.
	row = r.pool.QueryRow(ctx,
		`SELECT `+cols+` FROM merchants WHERE slug = 'hypermarket' LIMIT 1`)
	m, err = scanMerchant(row)
	if err != nil {
		return taxonomy.Merchant{}, fmt.Errorf("official merchant: %w", err)
	}
	return m, nil
}
