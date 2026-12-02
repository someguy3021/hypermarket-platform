// Package authjwt validates the auth service's HS256 access tokens.
// The secret is shared with hm.auth by configuration (demo scope: one
// trust namespace, one issuer — asymmetric keys would be the production
// upgrade path).
package authjwt

import (
	"errors"
	"fmt"

	"github.com/golang-jwt/jwt/v5"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewauth"
)

const issuer = "hm-auth"

// Validator implements viewauth.TokenValidator.
type Validator struct {
	secret []byte
}

func New(secret string) *Validator {
	return &Validator{secret: []byte(secret)}
}

type claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

func (v *Validator) Parse(token string) (viewauth.Identity, error) {
	parsed, err := jwt.ParseWithClaims(token, &claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return v.secret, nil
	}, jwt.WithIssuer(issuer), jwt.WithValidMethods([]string{"HS256"}))
	if err != nil || !parsed.Valid {
		return viewauth.Identity{}, fmt.Errorf("invalid access token")
	}
	c, ok := parsed.Claims.(*claims)
	if !ok {
		return viewauth.Identity{}, errors.New("bad claims")
	}
	return viewauth.Identity{UserID: c.Subject, Role: c.Role}, nil
}

var _ viewauth.TokenValidator = (*Validator)(nil)
