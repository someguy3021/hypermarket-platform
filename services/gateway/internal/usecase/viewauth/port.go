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
	Username string
	Password string
}

// TokenPair is an access+refresh answer from the auth service.
type TokenPair struct {
	UserID       string
	Role         string
	AccessToken  string
	RefreshToken string
}

// AuthPort proxies the auth service's endpoints.
type AuthPort interface {
	Register(ctx context.Context, c Credentials) (string, error)
	Login(ctx context.Context, c Credentials) (TokenPair, error)
	Refresh(ctx context.Context, refreshToken string) (TokenPair, error)
}
