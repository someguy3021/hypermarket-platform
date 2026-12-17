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
	owner := resolveCartOwner(req.GetSessionId(), req.GetUserId())
	if _, err := s.svc.AddItem(ctx, owner, req.GetSku(), req.GetQuantity()); err != nil {
		return nil, mapError(s.log, err)
	}
	return &cartv1.AddItemResponse{}, nil
}

// SetItemQuantity sets an exact line quantity (0 = remove the line).
func (s *Server) SetItemQuantity(ctx context.Context, req *cartv1.SetItemQuantityRequest) (*cartv1.SetItemQuantityResponse, error) {
	owner := resolveCartOwner(req.GetSessionId(), req.GetUserId())
	if _, err := s.svc.SetQuantity(ctx, owner, req.GetSku(), req.GetQuantity()); err != nil {
		return nil, mapError(s.log, err)
	}
	return &cartv1.SetItemQuantityResponse{}, nil
}

func (s *Server) GetCart(ctx context.Context, req *cartv1.GetCartRequest) (*cartv1.GetCartResponse, error) {
	c, err := s.svc.Get(ctx, resolveCartOwner(req.GetSessionId(), req.GetUserId()))
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &cartv1.GetCartResponse{Cart: toProto(c)}, nil
}

func (s *Server) RemoveItem(ctx context.Context, req *cartv1.RemoveItemRequest) (*cartv1.RemoveItemResponse, error) {
	owner := resolveCartOwner(req.GetSessionId(), req.GetUserId())
	if _, err := s.svc.Remove(ctx, owner, req.GetSku()); err != nil {
		return nil, mapError(s.log, err)
	}
	return &cartv1.RemoveItemResponse{}, nil
}

func (s *Server) ClearCart(ctx context.Context, req *cartv1.ClearCartRequest) (*cartv1.ClearCartResponse, error) {
	owner := resolveCartOwner(req.GetSessionId(), req.GetUserId())
	if err := s.svc.Clear(ctx, owner); err != nil {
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

// MergeCart flows the guest cart into the user's cart (login flow).
func (s *Server) MergeCart(ctx context.Context, req *cartv1.MergeCartRequest) (*cartv1.MergeCartResponse, error) {
	merged, err := s.svc.Merge(ctx, req.GetSessionId(), req.GetUserId())
	if err != nil {
		return nil, mapError(s.log, err)
	}
	return &cartv1.MergeCartResponse{Cart: toProto(merged)}, nil
}

// resolveCartOwner picks the cart owner: the signed-in user's id wins over
// the anonymous session id (see hm.cart.v1 MergeCart).
func resolveCartOwner(sessionID, userID string) string {
	if userID != "" {
		return userID
	}
	return sessionID
}
