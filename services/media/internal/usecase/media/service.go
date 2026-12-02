// Package media is the media application layer: validate, resize, store by
// content hash. Storage details live in the adapter.
package media

import (
	"context"
	"fmt"

	mediadomain "github.com/someguy3021/hypermarket-platform/services/media/internal/domain/media"
)

// Store is the driven port: content-addressed image storage.
type Store interface {
	// Put resizes the image (longest side -> ThumbMaxSide), encodes it and
	// saves it under its content hash. Returns the stored file name.
	Put(ctx context.Context, name string, data []byte) (string, error)
	// Open returns the stored file bytes.
	Open(ctx context.Context, name string) ([]byte, error)
}

// Service orchestrates media use cases.
type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

// Upload validates and stores one image; the returned name is addressed by
// content, so identical uploads dedupe naturally.
func (s *Service) Upload(ctx context.Context, name string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("%w: empty upload", mediadomain.ErrInvalid)
	}
	if len(data) > mediadomain.MaxUploadBytes {
		return "", fmt.Errorf("%w: upload exceeds %d bytes", mediadomain.ErrInvalid, mediadomain.MaxUploadBytes)
	}
	stored, err := s.store.Put(ctx, name, data)
	if err != nil {
		return "", fmt.Errorf("store image: %w", err)
	}
	return stored, nil
}

// Open serves a stored image.
func (s *Service) Open(ctx context.Context, name string) ([]byte, error) {
	return s.store.Open(ctx, name)
}
