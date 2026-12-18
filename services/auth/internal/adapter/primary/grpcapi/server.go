// Package grpcapi is the auth primary adapter: hm.auth.v1 over gRPC.
package grpcapi

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/auth/v1"
	"github.com/someguy3021/hypermarket-platform/services/auth/internal/domain/user"
	"github.com/someguy3021/hypermarket-platform/services/auth/internal/usecase/auth"
)

// Server implements authv1.AuthServiceServer.
type Server struct {
	authv1.UnimplementedAuthServiceServer
	svc *auth.Service
	log *slog.Logger
}

func NewServer(svc *auth.Service, log *slog.Logger) *Server {
	return &Server{svc: svc, log: log}
}

func (s *Server) Register(ctx context.Context, req *authv1.RegisterRequest) (*authv1.RegisterResponse, error) {
	u, err := s.svc.Register(ctx, req.GetUsername(), req.GetPassword(), req.GetRole())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &authv1.RegisterResponse{UserId: u.ID}, nil
}

func (s *Server) Login(ctx context.Context, req *authv1.LoginRequest) (*authv1.LoginResponse, error) {
	pair, err := s.svc.Login(ctx, req.GetUsername(), req.GetPassword())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &authv1.LoginResponse{
		UserId:       pair.UserID,
		Role:         pair.Role,
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
	}, nil
}

func (s *Server) Refresh(ctx context.Context, req *authv1.RefreshRequest) (*authv1.RefreshResponse, error) {
	pair, err := s.svc.Refresh(ctx, req.GetRefreshToken())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &authv1.RefreshResponse{AccessToken: pair.AccessToken, RefreshToken: pair.RefreshToken}, nil
}

func (s *Server) Me(ctx context.Context, req *authv1.MeRequest) (*authv1.MeResponse, error) {
	u, err := s.svc.Me(ctx, req.GetAccessToken())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &authv1.MeResponse{UserId: u.ID, Role: string(u.Role)}, nil
}

func mapError(log *slog.Logger, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, user.ErrNotFound):
		return status.Error(codes.NotFound, "not found")
	case errors.Is(err, user.ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, auth.ErrInvalidQuery):
		return status.Error(codes.InvalidArgument, "invalid request")
	case errors.Is(err, user.ErrUsernameTaken):
		return status.Error(codes.AlreadyExists, "username taken")
	case errors.Is(err, user.ErrBadCredentials):
		return status.Error(codes.Unauthenticated, "bad credentials")
	case errors.Is(err, auth.ErrReuseDetected):
		// Tell the client the session died, not the reason it was stolen.
		return status.Error(codes.Unauthenticated, "session revoked")
	default:
		log.Error("internal error", "error", err)
		return status.Error(codes.Internal, "internal error")
	}
}
