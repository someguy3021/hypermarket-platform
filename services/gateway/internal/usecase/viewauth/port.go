// Package viewauth is the gateway's application layer for identity: token
// verification and thin auth service proxies (register/login/refresh).
package viewauth

import (
	"context"
	"errors"
)

// Identity is the verified access-token payload.
type Identity struct {
	UserID string
	Role   string
}

// ErrUnauthenticated marks missing/invalid credentials.
var ErrUnauthenticated = errors.New("viewauth: unauthenticated")

// TokenValidator verifies access tokens into identities.
type TokenValidator interface {
	Parse(token string) (Identity, error)
}

// Credentials is a register/login payload.
type Credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role,omitempty"`
}

// TokenPair is an access+refresh answer from the auth service. JSON tags
// match the storefront contract (snake_case) — the default marshal emits
// Go names, which the login page cannot read.
type TokenPair struct {
	UserID       string `json:"user_id"`
	Role         string `json:"role"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

// AuthPort proxies the auth service's endpoints.
type AuthPort interface {
	Register(ctx context.Context, c Credentials) (string, error)
	Login(ctx context.Context, c Credentials) (TokenPair, error)
	Refresh(ctx context.Context, refreshToken string) (TokenPair, error)
}
