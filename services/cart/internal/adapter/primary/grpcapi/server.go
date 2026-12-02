// Package grpcapi is the cart primary adapter: hm.cart.v1 over gRPC.
package grpcapi

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cartv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/cart/v1"
	"github.com/someguy3021/hypermarket-platform/services/cart/internal/domain/cart"
	"github.com/someguy3021/hypermarket-platform/services/cart/internal/usecase/cartbasket"
)

// Server implements cartv1.CartServiceServer.
type Server struct {
	cartv1.UnimplementedCartServiceServer
	svc *cartbasket.Service
	log *slog.Logger
}

func NewServer(svc *cartbasket.Service, log *slog.Logger) *Server {
	return &Server{svc: svc, log: log}
}

func (s *Server) AddItem(ctx context.Context, req *cartv1.AddItemRequest) (*cartv1.AddItemResponse, error) {
	if _, err := s.svc.AddItem(ctx, req.GetSessionId(), req.GetSku(), req.GetQuantity()); err != nil {
		return nil, mapError(s.log, err)
	}
	return &cartv1.AddItemResponse{}, nil
}

func (s *Server) GetCart(ctx context.Context, req *cartv1.GetCartRequest) (*cartv1.GetCartResponse, error) {
	c, err := s.svc.Get(ctx, req.GetSessionId())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &cartv1.GetCartResponse{Cart: toProto(c)}, nil
}

func (s *Server) RemoveItem(ctx context.Context, req *cartv1.RemoveItemRequest) (*cartv1.RemoveItemResponse, error) {
	if _, err := s.svc.Remove(ctx, req.GetSessionId(), req.GetSku()); err != nil {
		return nil, mapError(s.log, err)
	}
	return &cartv1.RemoveItemResponse{}, nil
}

func (s *Server) ClearCart(ctx context.Context, req *cartv1.ClearCartRequest) (*cartv1.ClearCartResponse, error) {
	if err := s.svc.Clear(ctx, req.GetSessionId()); err != nil {
		return nil, mapError(s.log, err)
	}
	return &cartv1.ClearCartResponse{}, nil
}

func toProto(c cart.Cart) *cartv1.Cart {
	out := &cartv1.Cart{Items: make([]*cartv1.CartItem, 0, len(c.Items))}
	for _, it := range c.Items {
		out.Items = append(out.Items, &cartv1.CartItem{Sku: it.SKU, Quantity: it.Quantity})
	}
	return out
}

func mapError(log *slog.Logger, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, cartbasket.ErrInvalidQuery):
		return status.Error(codes.InvalidArgument, "invalid request")
	default:
		log.Error("internal error", "error", err)
		return status.Error(codes.Internal, "internal error")
	}
}
