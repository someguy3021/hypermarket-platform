package grpcapi

import (
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

// mapError translates use case and domain errors into gRPC status codes.
// Internal causes are never sent to the caller verbatim.
func mapError(log *slog.Logger, err error) error {
	switch {
	case errors.Is(err, product.ErrNotFound):
		return status.Error(codes.NotFound, "product not found")
	case errors.Is(err, catalog.ErrInvalidQuery):
		return status.Error(codes.InvalidArgument, "invalid request")
	case err == nil:
		return nil
	default:
		log.Error("internal error", "error", err)
		return status.Error(codes.Internal, "internal error")
	}
}
