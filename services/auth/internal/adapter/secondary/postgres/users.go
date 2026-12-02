// Package postgres is the auth secondary adapter: users and refresh-token
// storage (hashes only — plaintext refresh tokens are never stored).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/someguy3021/hypermarket-platform/services/auth/internal/domain/user"
	"github.com/someguy3021/hypermarket-platform/services/auth/internal/usecase/auth"
)

const usernameViolation = "users_username_key"

// UserRepository implements auth.UserStore.
type UserRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

func (r *UserRepository) Create(ctx context.Context, username, passwordHash string, role user.Role) (user.User, error) {
	var (
		id  uuid.UUID
		out user.User
	)
	err := r.pool.QueryRow(ctx,
		`INSERT INTO users (username, password_hash, role) VALUES ($1, $2, $3)
		 RETURNING id, username, role`,
		username, passwordHash, string(role)).Scan(&id, &out.Username, &out.Role)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == usernameViolation {
			return user.User{}, user.ErrUsernameTaken
		}
		return user.User{}, fmt.Errorf("insert user: %w", err)
	}
	out.ID, out.Role = id.String(), user.Role(out.Role)
	return out, nil
}

func (r *UserRepository) FindByUsername(ctx context.Context, username string) (user.User, string, error) {
	var (
		id   uuid.UUID
		out  user.User
		hash string
	)
	err := r.pool.QueryRow(ctx,
		`SELECT id, username, role, password_hash FROM users WHERE username = $1`, username).
		Scan(&id, &out.Username, &out.Role, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.User{}, "", user.ErrNotFound
	}
	if err != nil {
		return user.User{}, "", fmt.Errorf("find user: %w", err)
	}
	out.ID, out.Role = id.String(), user.Role(out.Role)
	return out, hash, nil
}

func (r *UserRepository) FindByID(ctx context.Context, id string) (user.User, error) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return user.User{}, user.ErrNotFound
	}
	var (
		scanned uuid.UUID
		out     user.User
		role    string
	)
	err = r.pool.QueryRow(ctx,
		`SELECT id, username, role FROM users WHERE id = $1`, uid).
		Scan(&scanned, &out.Username, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.User{}, user.ErrNotFound
	}
	if err != nil {
		return user.User{}, fmt.Errorf("find user by id: %w", err)
	}
	out.ID = scanned.String()
	out.Role = user.Role(role)
	return out, nil
}

func (r *UserRepository) InsertRefreshToken(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return fmt.Errorf("parse user id: %w", err)
	}
	_, err = r.pool.Exec(ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		uid, tokenHash, expiresAt)
	if err != nil {
		return fmt.Errorf("insert refresh token: %w", err)
	}
	return nil
}

func (r *UserRepository) FindRefreshToken(ctx context.Context, tokenHash string) (string, bool, time.Time, error) {
	var (
		userID    uuid.UUID
		revoked   bool
		expiresAt time.Time
	)
	err := r.pool.QueryRow(ctx,
		`SELECT user_id, revoked_at IS NOT NULL, expires_at
		 FROM refresh_tokens WHERE token_hash = $1`, tokenHash).
		Scan(&userID, &revoked, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, time.Time{}, user.ErrNotFound
	}
	if err != nil {
		return "", false, time.Time{}, fmt.Errorf("find refresh token: %w", err)
	}
	return userID.String(), revoked, expiresAt, nil
}

func (r *UserRepository) RevokeRefreshToken(ctx context.Context, tokenHash string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`,
		tokenHash)
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}

func (r *UserRepository) RevokeAllUserTokens(ctx context.Context, userID string) error {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return fmt.Errorf("parse user id: %w", err)
	}
	_, err = r.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, uid)
	if err != nil {
		return fmt.Errorf("revoke all user tokens: %w", err)
	}
	return nil
}

// BcryptHasher implements auth.PasswordHasher.
type BcryptHasher struct{}

func (BcryptHasher) Hash(plain string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

func (BcryptHasher) Compare(hash, plain string) error {
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) != nil {
		return user.ErrBadCredentials
	}
	return nil
}

var (
	_ auth.UserStore      = (*UserRepository)(nil)
	_ auth.PasswordHasher = BcryptHasher{}
)
