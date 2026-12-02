// Package grpcapi is the analytics primary adapter: hm.analytics.v1 gRPC.
package grpcapi

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	analyticsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/analytics/v1"
	"github.com/someguy3021/hypermarket-platform/services/analytics/internal/usecase/analytics"
)

// Server implements analyticsv1.AnalyticsServiceServer.
type Server struct {
	analyticsv1.UnimplementedAnalyticsServiceServer
	svc *analytics.Service
	log *slog.Logger
}

func NewServer(svc *analytics.Service, log *slog.Logger) *Server {
	return &Server{svc: svc, log: log}
}

func (s *Server) GetStats(ctx context.Context, _ *analyticsv1.GetStatsRequest) (*analyticsv1.GetStatsResponse, error) {
	stats, err := s.svc.Totals(ctx)
	if err != nil {
		s.log.Error("totals failed", "error", err)
		return nil, status.Error(codes.Internal, "internal error")
	}
	out := &analyticsv1.GetStatsResponse{
		OrdersTotal:       stats.OrdersTotal,
		RevenueMinorTotal: stats.RevenueMinorTot,
		UpdatedAt:         stats.UpdatedAt.Format(time.RFC3339),
	}
	for statusName, orders := range stats.ByStatus {
		out.ByStatus = append(out.ByStatus, &analyticsv1.StatusCount{
			Status:       statusName,
			Orders:       orders,
			RevenueMinor: stats.RevenueByStatus[statusName],
		})
	}
	return out, nil
}

var _ analyticsv1.AnalyticsServiceServer = (*Server)(nil)
