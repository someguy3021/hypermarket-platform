// Package grpcapi is the admin primary adapter: one hm.admin.v1 surface
// proxying checkout, inventory and notifications. No own database — the
// admin owns no aggregates of its own (campaigns are cut from scope).
package grpcapi

import (
	"context"

	"fmt"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	adminv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/admin/v1"
	checkoutv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/checkout/v1"
	inventoryv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/inventory/v1"
	notificationsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/notifications/v1"
)

// Clients bundles the downstream contracts the admin surface aggregates.
type Clients struct {
	Checkout      checkoutv1.CheckoutServiceClient
	Inventory     inventoryv1.InventoryServiceClient
	Notifications notificationsv1.NotificationsServiceClient
}

// Server implements adminv1.AdminServiceServer.
type Server struct {
	adminv1.UnimplementedAdminServiceServer
	clients Clients
	timeout time.Duration
	log     *slog.Logger
}

func NewServer(clients Clients, timeout time.Duration, log *slog.Logger) *Server {
	return &Server{clients: clients, timeout: timeout, log: log}
}

func (s *Server) ListOrders(ctx context.Context, req *adminv1.ListOrdersRequest) (*adminv1.ListOrdersResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	resp, err := s.clients.Checkout.ListOrders(ctx, &checkoutv1.ListOrdersRequest{
		UserId:    req.GetUserId(),
		PageSize:  req.GetPageSize(),
		PageToken: req.GetPageToken(),
	})
	if err != nil {
		return nil, s.wrap("list orders", err)
	}
	return &adminv1.ListOrdersResponse{
		Orders:        resp.GetOrders(),
		NextPageToken: resp.GetNextPageToken(),
	}, nil
}

func (s *Server) SetStock(ctx context.Context, req *adminv1.SetStockRequest) (*adminv1.SetStockResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	if _, err := s.clients.Inventory.SetStock(ctx, &inventoryv1.SetStockRequest{
		Sku:       req.GetSku(),
		Available: req.GetAvailable(),
	}); err != nil {
		return nil, s.wrap("set stock", err)
	}
	return &adminv1.SetStockResponse{}, nil
}

func (s *Server) ListNotifications(ctx context.Context, req *adminv1.ListNotificationsRequest) (*adminv1.ListNotificationsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	resp, err := s.clients.Notifications.ListNotifications(ctx, &notificationsv1.ListNotificationsRequest{
		PageSize:  req.GetPageSize(),
		PageToken: req.GetPageToken(),
	})
	if err != nil {
		return nil, s.wrap("list notifications", err)
	}
	return &adminv1.ListNotificationsResponse{
		Notifications: resp.GetNotifications(),
		NextPageToken: resp.GetNextPageToken(),
	}, nil
}

func (s *Server) wrap(op string, err error) error {
	if status.Code(err) == codes.OK {
		return nil
	}
	s.log.Error("admin proxy failed", "op", op, "error", err)
	return status.Error(codes.Unavailable, fmt.Sprintf("%s: upstream unavailable", op))
}

var _ adminv1.AdminServiceServer = (*Server)(nil)
