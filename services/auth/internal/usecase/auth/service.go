// Package auth is the auth application layer: registration, login and
// refresh-token rotation with reuse detection.
package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/someguy3021/hypermarket-platform/services/auth/internal/domain/user"
)

// Sentinel errors surfaced to the transport.
var (
	ErrInvalidQuery      = errors.New("auth: invalid query")
	ErrReuseDetected     = errors.New("auth: refresh token reuse detected")
)

const (
	accessTTL  = 15 * time.Minute
	refreshTTL = 30 * 24 * time.Hour
	roleBuyer  = user.RoleBuyer
)

// UserStore persists identities and refresh tokens.
type UserStore interface {
	// Create inserts the user; username conflict yields user.ErrUsernameTaken.
	Create(ctx context.Context, username, passwordHash string, role user.Role) (user.User, error)
	FindByUsername(ctx context.Context, username string) (user.User, string /*hash*/, error)
	FindByID(ctx context.Context, id string) (user.User, error)
	// InsertRefreshToken stores the hash of an unrevoked token.
	InsertRefreshToken(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error
	// FindRefreshToken returns (userID, revoked, expiresAt) for a hash.
	FindRefreshToken(ctx context.Context, tokenHash string) (string, bool, time.Time, error)
	RevokeRefreshToken(ctx context.Context, tokenHash string) error
	// RevokeAllUserTokens is the reuse-detection response.
	RevokeAllUserTokens(ctx context.Context, userID string) error
}

// PasswordHasher abstracts bcrypt.
type PasswordHasher interface {
	Hash(plain string) (string, error)
	Compare(hash, plain string) error
}

// TokenIssuer mints and verifies access JWTs and opaque refresh tokens.
type TokenIssuer interface {
	NewAccessToken(u user.User) (string, error)
	ParseAccessToken(token string) (user.User, error)
	// NewRefreshToken returns (opaque token, sha256 hash).
	NewRefreshToken() (string, string, error)
}

// TokenPair is a fresh access+refresh pair.
type TokenPair struct {
	UserID       string
	Role         string
	AccessToken  string
	RefreshToken string
}

// Service orchestrates auth use cases.
type Service struct {
	users   UserStore
	hasher  PasswordHasher
	tokens  TokenIssuer
}

func NewService(users UserStore, hasher PasswordHasher, tokens TokenIssuer) *Service {
	return &Service{users: users, hasher: hasher, tokens: tokens}
}

// Register creates a buyer account.
func (s *Service) Register(ctx context.Context, username, password, role string) (user.User, error) {
	if err := user.ValidateNew(username, password); err != nil {
		return user.User{}, err
	}
	// Only buyer/seller are registrable; admin is seeded, never self-created.
	switch role {
	case "", user.RoleBuyer.String():
		role = user.RoleBuyer.String()
	case user.RoleSeller.String():
		role = user.RoleSeller.String()
	default:
		return user.User{}, fmt.Errorf("%w: role %q is not registrable", ErrInvalidCredentials, role)
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return user.User{}, fmt.Errorf("hash password: %w", err)
	}
	return s.users.Create(ctx, username, hash, role)
}

// Login verifies credentials and issues the first token pair.
func (s *Service) Login(ctx context.Context, username, password string) (TokenPair, error) {
	u, hash, err := s.users.FindByUsername(ctx, username)
	if errors.Is(err, user.ErrNotFound) {
		return TokenPair{}, user.ErrBadCredentials
	}
	if err != nil {
		return TokenPair{}, fmt.Errorf("find user: %w", err)
	}
	if err := s.hasher.Compare(hash, password); err != nil {
		return TokenPair{}, user.ErrBadCredentials
	}
	return s.issuePair(ctx, u)
}

// Refresh rotates the pair. Presenting an already-revoked token is treated
// as theft: the whole session is revoked (reuse detection).
func (s *Service) Refresh(ctx context.Context, presented string) (TokenPair, error) {
	if presented == "" {
		return TokenPair{}, fmt.Errorf("%w: refresh_token is required", ErrInvalidQuery)
	}
	hash := hashToken(presented)
	userID, revoked, expiresAt, err := s.users.FindRefreshToken(ctx, hash)
	if err != nil {
		return TokenPair{}, fmt.Errorf("find refresh token: %w", err)
	}
	if expiresAt.Before(time.Now()) {
		return TokenPair{}, user.ErrBadCredentials
	}
	if revoked {
		_ = s.users.RevokeAllUserTokens(ctx, userID)
		return TokenPair{}, ErrReuseDetected
	}

	u, err := s.byID(ctx, userID)
	if err != nil {
		return TokenPair{}, err
	}
	// Rotate: old token dies with this call.
	if err := s.users.RevokeRefreshToken(ctx, hash); err != nil {
		return TokenPair{}, fmt.Errorf("revoke presented token: %w", err)
	}
	return s.issuePair(ctx, u)
}

// Me decodes an access token back into the identity.
func (s *Service) Me(_ context.Context, accessToken string) (user.User, error) {
	return s.tokens.ParseAccessToken(accessToken)
}

func (s *Service) issuePair(ctx context.Context, u user.User) (TokenPair, error) {
	access, err := s.tokens.NewAccessToken(u)
	if err != nil {
		return TokenPair{}, fmt.Errorf("mint access token: %w", err)
	}
	refresh, hash, err := s.tokens.NewRefreshToken()
	if err != nil {
		return TokenPair{}, fmt.Errorf("mint refresh token: %w", err)
	}
	if err := s.users.InsertRefreshToken(ctx, u.ID, hash, time.Now().Add(refreshTTL)); err != nil {
		return TokenPair{}, fmt.Errorf("store refresh token: %w", err)
	}
	return TokenPair{
		UserID:       u.ID,
		Role:         string(u.Role),
		AccessToken:  access,
		RefreshToken: refresh,
	}, nil
}

func (s *Service) byID(ctx context.Context, id string) (user.User, error) {
	u, err := s.users.FindByID(ctx, id)
	if err != nil {
		return user.User{}, fmt.Errorf("find user by id: %w", err)
	}
	return u, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
