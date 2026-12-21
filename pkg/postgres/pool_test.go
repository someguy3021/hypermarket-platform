package postgres

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestNewRequiresDSN: the boot contract — no DSN, no pool.
func TestNewRequiresDSN(t *testing.T) {
	t.Parallel()

	if _, err := New(context.Background(), Config{}); err == nil {
		t.Fatal("empty DSN must fail")
	}
}

// TestNewRejectsGarbageDSN: parse errors surface before the boot proceeds.
func TestNewRejectsGarbageDSN(t *testing.T) {
	t.Parallel()

	if _, err := New(context.Background(), Config{DSN: "garbage-not-a-url"}); err == nil {
		t.Fatal("garbage DSN must fail")
	}
}

// TestIntegrationPoolPingAndProbe: live path — pg.New pings the pool and
// Probe answers readiness against a real Postgres. TEST_PG_DSN points at
// the compose postgres (host port 5433); skipped when unset.
func TestIntegrationPoolPingAndProbe(t *testing.T) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	p, err := New(ctx, Config{DSN: dsn, MaxConns: 2})
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	defer p.Close()

	if err := (Probe{Pool: p}).Check(ctx); err != nil {
		t.Fatalf("readiness probe: %v", err)
	}
}
