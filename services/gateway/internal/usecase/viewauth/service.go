package viewauth

import (
	"context"
	"fmt"
)

// Service orchestrates identity use cases (thin: the auth service owns the
// domain; the gateway only needs verification and pass-through).
type Service struct {
	validator TokenValidator
	auth      AuthPort
}

func NewService(validator TokenValidator, auth AuthPort) *Service {
	return &Service{validator: validator, auth: auth}
}

// IdentityFrom validates a bearer access token.
func (s *Service) IdentityFrom(ctx context.Context, bearer string) (Identity, error) {
	if bearer == "" {
		return Identity{}, ErrUnauthenticated
	}
	return s.validator.Parse(bearer)
}

func (s *Service) Register(ctx context.Context, c Credentials) (string, error) {
	if c.Username == "" || c.Password == "" {
		return "", fmt.Errorf("%w: username and password are required", ErrUnauthenticated)
	}
	return s.auth.Register(ctx, c)
}

func (s *Service) Login(ctx context.Context, c Credentials) (TokenPair, error) {
	if c.Username == "" || c.Password == "" {
		return TokenPair{}, fmt.Errorf("%w: username and password are required", ErrUnauthenticated)
	}
	return s.auth.Login(ctx, c)
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (TokenPair, error) {
	if refreshToken == "" {
		return TokenPair{}, fmt.Errorf("%w: refresh token is required", ErrUnauthenticated)
	}
	return s.auth.Refresh(ctx, refreshToken)
}
