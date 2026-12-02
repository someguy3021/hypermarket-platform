// Package postgres is the analytics secondary adapter: delivery-id dedupe
// and daily aggregates in one transaction.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/analytics/internal/usecase/analytics"
)

// Repository implements analytics.Repository.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Ingest(ctx context.Context, e analytics.IngestEvent) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin ingest: %w", err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`INSERT INTO order_events_ingested (delivery_id) VALUES ($1)
		 ON CONFLICT (delivery_id) DO NOTHING`, e.DeliveryID)
	if err != nil {
		return false, fmt.Errorf("insert delivery: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil // duplicate delivery
	}
	day := e.OccurredAt.UTC().Truncate(24 * time.Hour)
	if _, err := tx.Exec(ctx,
		`INSERT INTO analytics_daily (day, status, orders, revenue_minor) VALUES ($1, $2, 1, $3)
		 ON CONFLICT (day, status) DO UPDATE
		 SET orders = analytics_daily.orders + 1,
		     revenue_minor = analytics_daily.revenue_minor + $3,
		     updated_at = now()`,
		day, e.Status, e.TotalMinor); err != nil {
		return false, fmt.Errorf("upsert daily aggregate: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit ingest: %w", err)
	}
	return true, nil
}

func (r *Repository) Totals(ctx context.Context) (analytics.Stats, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT status, orders, revenue_minor FROM analytics_daily`)
	if err != nil {
		return analytics.Stats{}, fmt.Errorf("totals: %w", err)
	}
	defer rows.Close()

	stats := analytics.Stats{
		ByStatus:        map[string]int64{},
		RevenueByStatus: map[string]int64{},
		UpdatedAt:       time.Now().UTC(),
	}
	for rows.Next() {
		var status string
		var orders, revenue int64
		if err := rows.Scan(&status, &orders, &revenue); err != nil {
			return analytics.Stats{}, fmt.Errorf("scan totals: %w", err)
		}
		stats.ByStatus[status] += orders
		stats.RevenueByStatus[status] += revenue
		stats.OrdersTotal += orders
		stats.RevenueMinorTot += revenue
	}
	return stats, rows.Err()
}

var _ analytics.Repository = (*Repository)(nil)
