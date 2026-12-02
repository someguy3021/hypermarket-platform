package grpcapi

import (
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/someguy3021/hypermarket-platform/services/admin/internal/domain/campaign"
	"github.com/someguy3021/hypermarket-platform/services/admin/internal/usecase/campaigns"
)

// mapError translates domain/usecase errors into gRPC codes.
func mapError(log *slog.Logger, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, campaign.ErrNotFound):
		return status.Error(codes.NotFound, "campaign not found")
	case errors.Is(err, campaign.ErrInvalid), errors.Is(err, campaigns.ErrInvalidQuery):
		return status.Error(codes.InvalidArgument, "invalid request")
	default:
		log.Error("internal error", "error", err)
		return status.Error(codes.Internal, "internal error")
	}
}
