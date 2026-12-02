// Package grpcapi is the notifications primary adapter: hm.notifications.v1
// over gRPC (consumed by the admin UI in stage 6).
package grpcapi

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	notificationsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/notifications/v1"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/domain/notification"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/usecase/feed"
)

// Server implements notificationsv1.NotificationsServiceServer.
type Server struct {
	notificationsv1.UnimplementedNotificationsServiceServer
	svc *feed.Service
	log *slog.Logger
}

func NewServer(svc *feed.Service, log *slog.Logger) *Server {
	return &Server{svc: svc, log: log}
}

func (s *Server) ListNotifications(ctx context.Context, req *notificationsv1.ListNotificationsRequest) (*notificationsv1.ListNotificationsResponse, error) {
	items, next, err := s.svc.List(ctx, feed.FeedQuery{
		OrderID: req.GetOrderId(),
		Cursor:  req.GetPageToken(),
		Limit:   int(req.GetPageSize()),
	})
	if err != nil {
		return nil, mapError(s.log, err)
	}
	out := &notificationsv1.ListNotificationsResponse{NextPageToken: next}
	for _, n := range items {
		out.Notifications = append(out.Notifications, toProto(n))
	}
	return out, nil
}

func toProto(n notification.Notification) *notificationsv1.Notification {
	return &notificationsv1.Notification{
		Id:        n.ID,
		OrderId:   n.OrderID,
		EventType: n.EventType,
		Text:      n.Text,
		CreatedAt: n.CreatedAt,
	}
}

func mapError(log *slog.Logger, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, notification.ErrNotFound):
		return status.Error(codes.NotFound, "notification not found")
	case errors.Is(err, feed.ErrInvalidQuery):
		return status.Error(codes.InvalidArgument, "invalid request")
	default:
		log.Error("internal error", "error", err)
		return status.Error(codes.Internal, "internal error")
	}
}
