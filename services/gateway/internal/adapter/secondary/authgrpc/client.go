// Package authgrpc implements viewauth.AuthPort over hm.auth.v1.
package authgrpc

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/auth/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewauth"
)

// Client implements viewauth.AuthPort.
type Client struct {
	auth    authv1.AuthServiceClient
	timeout time.Duration
}

func New(conn *grpc.ClientConn, timeout time.Duration) *Client {
	return &Client{auth: authv1.NewAuthServiceClient(conn), timeout: timeout}
}

func (c *Client) Register(ctx context.Context, cr viewauth.Credentials) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.auth.Register(ctx, &authv1.RegisterRequest{
		Username: cr.Username,
		Password: cr.Password,
		Role:     cr.Role,
	})
	if err != nil {
		return "", wrap(err)
	}
	return resp.GetUserId(), nil
}

func (c *Client) Login(ctx context.Context, cr viewauth.Credentials) (viewauth.TokenPair, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.auth.Login(ctx, &authv1.LoginRequest{
		Username: cr.Username, Password: cr.Password,
	})
	if err != nil {
		return viewauth.TokenPair{}, wrap(err)
	}
	return toPair(resp.GetUserId(), resp.GetRole(), resp.GetAccessToken(), resp.GetRefreshToken()), nil
}

func (c *Client) Refresh(ctx context.Context, refreshToken string) (viewauth.TokenPair, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.auth.Refresh(ctx, &authv1.RefreshRequest{RefreshToken: refreshToken})
	if err != nil {
		return viewauth.TokenPair{}, wrap(err)
	}
	return toPair(resp.GetAccessToken(), "", resp.GetAccessToken(), resp.GetRefreshToken()), nil
}

func toPair(userID, role, access, refresh string) viewauth.TokenPair {
	return viewauth.TokenPair{UserID: userID, Role: role, AccessToken: access, RefreshToken: refresh}
}

func wrap(err error) error {
	if status.Code(err) == codes.OK {
		return nil
	}
	return fmt.Errorf("authgrpc: %w", err)
}

var _ viewauth.AuthPort = (*Client)(nil)
