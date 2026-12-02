// Package media is the media domain: stored image files. Stdlib-only.
package media

import (
	"errors"
	"fmt"
)

// StoredImage is an image persisted by content hash.
type StoredImage struct {
	// Name is the content-addressed file name (hash + extension).
	Name string
	// URL is the public path the file is served from.
	URL string
}

var (
	// ErrInvalid signals a rejected upload.
	ErrInvalid = errors.New("media: invalid")
	// ErrUnsupported is a decode failure (not an image we can process).
	ErrUnsupported = fmt.Errorf("%w: unsupported image format", ErrInvalid)
)

// Limits — enforced before decoding anything.
const (
	MaxUploadBytes = 5 << 20 // 5 MiB
	// ThumbMaxSide is the resize target for the stored copy.
	ThumbMaxSide = 512
)
