// Integration tests for auth persistence: users and refresh tokens against
// a real Postgres. Set TEST_PG_DSN to enable (skipped otherwise); the suite
// applies the service's own migrations, so any empty database works.
package postgres

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/auth/internal/domain/user"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN is not set; integration test skipped")
	}
	return dsn
}

// newRepo migrates the scratch database and wipes auth tables.
func newRepo(t *testing.T) *UserRepository {
	t.Helper()
	dsn := testDSN(t)
	if err := Migrate(context.Background(), dsn, "up", slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	repo := NewUserRepository(pool)
	for _, q := range []string{`DELETE FROM refresh_tokens`, `DELETE FROM users`} {
		if _, err := repo.pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("reset: %v: %v", q, err)
		}
	}
	return repo
}

// TestIntegrationUserLifecycle: create -> find by username/id -> username
// taken is a domain outcome, not a driver error.
func TestIntegrationUserLifecycle(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	created, err := repo.Create(ctx, "smoke-user", "hash-1", user.RoleBuyer)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Username != "smoke-user" || created.Role != user.RoleBuyer {
		t.Fatalf("created: %+v", created)
	}

	byName, hash, err := repo.FindByUsername(ctx, "smoke-user")
	if err != nil || hash != "hash-1" {
		t.Fatalf("find by username: (%+v, %q, %v)", byName, hash, err)
	}
	if byName.ID != created.ID {
		t.Fatalf("id mismatch: %q vs %q", byName.ID, created.ID)
	}

	byID, err := repo.FindByID(ctx, created.ID)
	if err != nil || byID.Username != "smoke-user" {
		t.Fatalf("find by id: (%+v, %v)", byID, err)
	}

	if _, err := repo.Create(ctx, "smoke-user", "hash-2", user.RoleSeller); err != user.ErrUsernameTaken {
		t.Fatalf("duplicate username: %v, want ErrUsernameTaken", err)
	}
	if _, _, err := repo.FindByUsername(ctx, "ghost"); err != user.ErrNotFound {
		t.Fatalf("missing user: %v, want ErrNotFound", err)
	}
}

// TestIntegrationRefreshTokens: insert -> find -> revoke -> revoked flag
// visible; RevokeAllUserTokens wipes the whole user's set.
func TestIntegrationRefreshTokens(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	u, err := repo.Create(ctx, "token-user", "hash", user.RoleAdmin)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	exp := time.Now().Add(24 * time.Hour)
	if err := repo.InsertRefreshToken(ctx, u.ID, "tok-a", exp); err != nil {
		t.Fatalf("insert a: %v", err)
	}
	if err := repo.InsertRefreshToken(ctx, u.ID, "tok-b", exp); err != nil {
		t.Fatalf("insert b: %v", err)
	}

	owner, revoked, _, err := repo.FindRefreshToken(ctx, "tok-a")
	if err != nil || owner != u.ID || revoked {
		t.Fatalf("find a: (%q, %v, %v)", owner, revoked, err)
	}

	if err := repo.RevokeRefreshToken(ctx, "tok-a"); err != nil {
		t.Fatalf("revoke a: %v", err)
	}
	_, revoked, _, err = repo.FindRefreshToken(ctx, "tok-a")
	if err != nil || !revoked {
		t.Fatalf("revoked flag: (%v, %v)", revoked, err)
	}

	if err := repo.RevokeAllUserTokens(ctx, u.ID); err != nil {
		t.Fatalf("revoke all: %v", err)
	}
	_, revoked, _, _ = repo.FindRefreshToken(ctx, "tok-b")
	if !revoked {
		t.Fatal("tok-b must be revoked by RevokeAllUserTokens")
	}
	if _, _, _, err := repo.FindRefreshToken(ctx, "missing"); err != user.ErrNotFound {
		t.Fatalf("missing token: %v, want ErrNotFound", err)
	}
}
