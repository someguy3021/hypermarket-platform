package grpcapi

import (
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/someguy3021/hypermarket-platform/services/inventory/internal/domain/stock"
	"github.com/someguy3021/hypermarket-platform/services/inventory/internal/usecase/reservation"
)

func mapError(log *slog.Logger, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, stock.ErrNotFound):
		return status.Error(codes.NotFound, "sku not found")
	case errors.Is(err, reservation.ErrInvalidQuery):
		return status.Error(codes.InvalidArgument, "invalid request")
	default:
		log.Error("internal error", "error", err)
		return status.Error(codes.Internal, "internal error")
	}
}
