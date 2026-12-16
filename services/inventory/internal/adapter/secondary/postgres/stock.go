// Package postgres is the inventory secondary adapter. Oversell prevention
// is enforced by SQL: the Reserve transaction takes FOR UPDATE locks on the
// stock rows in deterministic SKU order (no deadlocks), validates all lines
// before writing anything (all-or-nothing), and relies on a partial unique
// index for the one-active-reservation-per-order invariant.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/inventory/internal/domain/stock"
	"github.com/someguy3021/hypermarket-platform/services/inventory/internal/usecase/reservation"
)

// oneActivePerOrder is the partial unique index guarding the
// one-active-reservation-per-order invariant; two transactions that raced
// through the idempotency lookup (both saw no rows) hit it on INSERT.
const oneActivePerOrder = "reservations_one_active_per_order"

// ProductRepository-style narrow adapter over the shared pool.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Reserve(ctx context.Context, cmd reservation.ReserveCmd) (reservation.ReserveResult, error) {
	orderID, err := uuid.Parse(cmd.OrderID)
	if err != nil {
		return reservation.ReserveResult{}, fmt.Errorf("%w: order_id must be a UUID", reservation.ErrInvalidQuery)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return reservation.ReserveResult{}, fmt.Errorf("begin reserve tx: %w", err)
	}
	defer tx.Rollback(ctx)

	// Idempotency: an active reservation for this order replays itself.
	var existing uuid.UUID
	err = tx.QueryRow(ctx,
		`SELECT reservation_id FROM reservations WHERE order_id = $1 AND status = 'active' FOR UPDATE`,
		orderID).Scan(&existing)
	switch {
	case err == nil:
		commitErr := tx.Commit(ctx)
		if commitErr != nil {
			return reservation.ReserveResult{}, fmt.Errorf("commit replay: %w", commitErr)
		}
		return reservation.ReserveResult{ReservationID: existing.String()}, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return reservation.ReserveResult{}, fmt.Errorf("lookup reservation: %w", err)
	}

	skus := make([]string, len(cmd.Items))
	for i, it := range cmd.Items {
		skus[i] = it.SKU
	}

	// Lock all involved stock rows up front, in normalized (sorted) order.
	type stockRow struct {
		sku       string
		available int32
	}
	rows, err := tx.Query(ctx,
		`SELECT sku, available FROM stock WHERE sku = ANY($1) ORDER BY sku FOR UPDATE`, skus)
	if err != nil {
		return reservation.ReserveResult{}, fmt.Errorf("lock stock rows: %w", err)
	}
	locked := make(map[string]int32, len(skus))
	for rows.Next() {
		var s stockRow
		if err := rows.Scan(&s.sku, &s.available); err != nil {
			rows.Close()
			return reservation.ReserveResult{}, fmt.Errorf("scan stock: %w", err)
		}
		locked[s.sku] = s.available
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return reservation.ReserveResult{}, fmt.Errorf("lock stock rows: %w", err)
	}

	// Validate every line before writing anything: all-or-nothing.
	var insufficient []stock.InsufficientItem
	for _, it := range cmd.Items {
		available, ok := locked[it.SKU]
		if !ok || available < it.Quantity {
			insufficient = append(insufficient, stock.InsufficientItem{
				SKU:       it.SKU,
				Requested: it.Quantity,
				Available: available,
			})
		}
	}
	if len(insufficient) > 0 {
		if err := tx.Rollback(ctx); err != nil {
			return reservation.ReserveResult{}, fmt.Errorf("rollback insufficient reserve: %w", err)
		}
		return reservation.ReserveResult{Insufficient: insufficient}, nil
	}

	// Decrease stock: one statement for all lines.
	quantities := make([]int32, len(cmd.Items))
	for i, it := range cmd.Items {
		quantities[i] = it.Quantity
	}
	tag, err := tx.Exec(ctx,
		`UPDATE stock s SET available = s.available - v.q, reserved = s.reserved + v.q,
		        version = s.version + 1, updated_at = now()
		 FROM unnest($1::text[], $2::int[]) AS v(sku, q)
		 WHERE s.sku = v.sku`, skus, quantities)
	if err != nil {
		return reservation.ReserveResult{}, fmt.Errorf("apply reservation: %w", err)
	}
	if tag.RowsAffected() != int64(len(skus)) {
		return reservation.ReserveResult{}, fmt.Errorf("apply reservation: affected %d of %d rows",
			tag.RowsAffected(), len(skus))
	}

	var reservationID uuid.UUID
	err = tx.QueryRow(ctx,
		`INSERT INTO reservations (order_id, status) VALUES ($1, 'active') RETURNING reservation_id`,
		orderID).Scan(&reservationID)
	if err != nil {
		var pgErr *pgconn.PgError
		// Another transaction raced through the idempotency lookup and
		// committed first. The failed INSERT aborted THIS transaction
		// (25P02: further statements are refused), so roll back and replay
		// outside it.
		if errors.As(err, &pgErr) && pgErr.ConstraintName == oneActivePerOrder {
			if rbErr := tx.Rollback(ctx); rbErr != nil {
				return reservation.ReserveResult{}, fmt.Errorf("rollback lost reserve race: %w", rbErr)
			}
			err = r.pool.QueryRow(ctx,
				`SELECT reservation_id FROM reservations WHERE order_id = $1 AND status = 'active'`,
				orderID).Scan(&reservationID)
			if err != nil {
				return reservation.ReserveResult{}, fmt.Errorf("replay lost reserve race: %w", err)
			}
			return reservation.ReserveResult{ReservationID: reservationID.String()}, nil
		}
		return reservation.ReserveResult{}, fmt.Errorf("insert reservation: %w", err)
	}
	for _, it := range cmd.Items {
		if _, err := tx.Exec(ctx,
			`INSERT INTO reservation_items (reservation_id, sku, quantity) VALUES ($1, $2, $3)`,
			reservationID, it.SKU, it.Quantity); err != nil {
			return reservation.ReserveResult{}, fmt.Errorf("insert reservation item: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return reservation.ReserveResult{}, fmt.Errorf("commit reserve: %w", err)
	}
	return reservation.ReserveResult{ReservationID: reservationID.String()}, nil
}

func (r *Repository) Release(ctx context.Context, orderID string) (bool, error) {
	oid, err := uuid.Parse(orderID)
	if err != nil {
		return false, fmt.Errorf("%w: order_id must be a UUID", reservation.ErrInvalidQuery)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin release tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var reservationID uuid.UUID
	err = tx.QueryRow(ctx,
		`SELECT reservation_id FROM reservations WHERE order_id = $1 AND status = 'active' FOR UPDATE`,
		oid).Scan(&reservationID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Idempotent no-op: nothing active to release.
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lookup reservation: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE stock s SET available = s.available + i.quantity, reserved = s.reserved - i.quantity,
		        version = s.version + 1, updated_at = now()
		 FROM reservation_items i
		 WHERE i.reservation_id = $1 AND s.sku = i.sku`, reservationID); err != nil {
		return false, fmt.Errorf("return stock: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE reservations SET status = 'released', released_at = now() WHERE reservation_id = $1`,
		reservationID); err != nil {
		return false, fmt.Errorf("mark released: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit release: %w", err)
	}
	return true, nil
}

func (r *Repository) Get(ctx context.Context, sku string) (reservation.StockView, bool, error) {
	var v reservation.StockView
	err := r.pool.QueryRow(ctx,
		`SELECT sku, available, reserved FROM stock WHERE sku = $1`, sku).
		Scan(&v.SKU, &v.Available, &v.Reserved)
	if errors.Is(err, pgx.ErrNoRows) {
		return reservation.StockView{}, false, nil
	}
	if err != nil {
		return reservation.StockView{}, false, fmt.Errorf("get stock: %w", err)
	}
	return v, true, nil
}

func (r *Repository) Upsert(ctx context.Context, sku string, available int32) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO stock (sku, available, reserved) VALUES ($1, $2, 0)
		 ON CONFLICT (sku) DO UPDATE SET available = EXCLUDED.available, version = stock.version + 1, updated_at = now()`,
		sku, available)
	if err != nil {
		return fmt.Errorf("upsert stock: %w", err)
	}
	return nil
}

var _ reservation.Repository = (*Repository)(nil)
