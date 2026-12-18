package authgrpc

// In-process wire tests for the gateway's auth client over bufconn:
// register/login/refresh against the actual generated contract.

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	authv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/auth/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewauth"
)

type stubServer struct {
	authv1.UnimplementedAuthServiceServer
	loginErr bool
}

func (s *stubServer) Register(_ context.Context, req *authv1.RegisterRequest) (*authv1.RegisterResponse, error) {
	if len(req.GetUsername()) < 3 {
		return nil, status.Error(codes.InvalidArgument, "username too short")
	}
	return &authv1.RegisterResponse{UserId: "u-new"}, nil
}

func (s *stubServer) Login(_ context.Context, req *authv1.LoginRequest) (*authv1.LoginResponse, error) {
	if s.loginErr || req.GetPassword() == "wrong" {
		return nil, status.Error(codes.Unauthenticated, "bad credentials")
	}
	return &authv1.LoginResponse{
		UserId: "u-1", Role: "buyer",
		AccessToken: "at-1", RefreshToken: "rt-1",
	}, nil
}

func (s *stubServer) Refresh(_ context.Context, req *authv1.RefreshRequest) (*authv1.RefreshResponse, error) {
	if req.GetRefreshToken() == "" {
		return nil, status.Error(codes.InvalidArgument, "refresh_token is required")
	}
	return &authv1.RefreshResponse{
		AccessToken: "at-2", RefreshToken: "rt-2",
	}, nil
}

func clientOnStub(t *testing.T, stub *stubServer) *Client {
	t.Helper()

	server := grpc.NewServer()
	authv1.RegisterAuthServiceServer(server, stub)
	lis := bufconn.Listen(64 * 1024)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(_ context.Context, _ string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc client: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return &Client{auth: authv1.NewAuthServiceClient(conn), timeout: 5 * time.Second}
}

func TestWireRegisterLoginRefresh(t *testing.T) {
	stub := &stubServer{}
	c := clientOnStub(t, stub)
	ctx := context.Background()

	// Register maps the user id; a short username maps InvalidArgument to
	// the view error.
	userID, err := c.Register(ctx, viewauth.Credentials{Username: "anna", Password: "password123"})
	if err != nil || userID != "u-new" {
		t.Fatalf("register: %q err=%v", userID, err)
	}
	// The wire error carries the upstream message (wrapped, grep-able).
	if _, err := c.Register(ctx, viewauth.Credentials{Username: "ab", Password: "password123"}); err == nil {
		t.Fatal("short username must error")
	}

	// Login maps the full token pair.
	pair, err := c.Login(ctx, viewauth.Credentials{Username: "anna", Password: "password123"})
	if err != nil || pair.AccessToken != "at-1" || pair.RefreshToken != "rt-1" || pair.Role != "buyer" {
		t.Fatalf("login drifted: %+v err=%v", pair, err)
	}
	// Bad credentials stay an auth-class error.
	stub.loginErr = true
	if _, err := c.Login(ctx, viewauth.Credentials{Username: "anna", Password: "wrong"}); err == nil {
		t.Fatal("bad login must error")
	}
	stub.loginErr = false

	// Refresh maps the rotated pair.
	pair2, err := c.Refresh(ctx, "rt-1")
	if err != nil || pair2.AccessToken != "at-2" {
		t.Fatalf("refresh drifted: %+v err=%v", pair2, err)
	}
}
