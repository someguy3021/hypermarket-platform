// Package postgres provides the shared pgx pool every SQL-backed service
// uses, plus a readiness probe that plugs straight into pkg/server via
// structural typing (no import of the server package needed).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Config is filled from service configuration (env-driven), not parsed here,
// so this package stays free of any config library dependency.
type Config struct {
	DSN      string
	MaxConns int32
	MinConns int32
}

// New opens the pool and pings it; failing here means Postgres is
// unreachable, which must abort the boot.
func New(ctx context.Context, cfg Config) (*pgxpool.Pool, error) {
	if cfg.DSN == "" {
		return nil, errors.New("postgres: DSN is required")
	}
	pc, err := pgxpool.ParseConfig(cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse dsn: %w", err)
	}
	if cfg.MaxConns > 0 {
		pc.MaxConns = cfg.MaxConns
	}
	if cfg.MinConns > 0 {
		pc.MinConns = cfg.MinConns
	}
	p, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, fmt.Errorf("postgres: create pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := p.Ping(pingCtx); err != nil {
		p.Close()
		return nil, fmt.Errorf("postgres: ping: %w", err)
	}
	return p, nil
}

// Probe implements the server.HealthChecker contract (Name + Check) for a
// pool: pass Probe{Pool: p} into server.Spec.Readiness.
type Probe struct {
	Pool *pgxpool.Pool
}

// Name implements server.HealthChecker.
func (p Probe) Name() string { return "postgres" }

// Check implements server.HealthChecker (readiness /readyz probe).
func (p Probe) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return p.Pool.Ping(ctx)
}
