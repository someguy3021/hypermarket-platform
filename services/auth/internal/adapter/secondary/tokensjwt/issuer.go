// Package tokensjwt is the auth token adapter: HS256 access JWTs and
// opaque random refresh tokens (only sha256 hashes are stored downstream).
package tokensjwt

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/someguy3021/hypermarket-platform/services/auth/internal/domain/user"
	"github.com/someguy3021/hypermarket-platform/services/auth/internal/usecase/auth"
)

const issuer = "hm-auth"

// Issuer implements auth.TokenIssuer.
type Issuer struct {
	secret    []byte
	accessTTL time.Duration
}

func New(secret string, accessTTL time.Duration) *Issuer {
	return &Issuer{secret: []byte(secret), accessTTL: accessTTL}
}

type claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

func (i *Issuer) NewAccessToken(u user.User) (string, error) {
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		Role: string(u.Role),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   u.ID,
			ExpiresAt: jwt.NewNumericDate(now.Add(i.accessTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	})
	signed, err := token.SignedString(i.secret)
	if err != nil {
		return "", fmt.Errorf("sign access token: %w", err)
	}
	return signed, nil
}

func (i *Issuer) ParseAccessToken(token string) (user.User, error) {
	parsed, err := jwt.ParseWithClaims(token, &claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return i.secret, nil
	}, jwt.WithIssuer(issuer), jwt.WithValidMethods([]string{"HS256"}))
	if err != nil || !parsed.Valid {
		return user.User{}, fmt.Errorf("%w: bad access token", user.ErrInvalid)
	}
	claims, ok := parsed.Claims.(*claims)
	if !ok {
		return user.User{}, fmt.Errorf("%w: bad claims", user.ErrInvalid)
	}
	if _, err := uuid.Parse(claims.Subject); err != nil {
		return user.User{}, fmt.Errorf("%w: bad subject", user.ErrInvalid)
	}
	return user.User{ID: claims.Subject, Role: user.Role(claims.Role)}, nil
}

func (i *Issuer) NewRefreshToken() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("random refresh token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(sum[:]), nil
}

var _ auth.TokenIssuer = (*Issuer)(nil)
