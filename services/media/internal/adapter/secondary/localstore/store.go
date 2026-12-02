// Package localstore is the media secondary adapter: resize (x/image/draw)
// and content-addressed files on a local directory (a volume in compose; a
// PersistentVolume in k8s). Production would swap this for object storage —
// the port is the seam.
package localstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	imgdraw "image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	xdraw "golang.org/x/image/draw"

	mediadomain "github.com/someguy3021/hypermarket-platform/services/media/internal/domain/media"
	"github.com/someguy3021/hypermarket-platform/services/media/internal/usecase/media"
)

// Store implements media.Store.
type Store struct {
	dir string
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create media dir: %w", err)
	}
	return &Store{dir: dir}, nil
}

// Put decodes the upload, resizes the longest side to ThumbMaxSide, encodes
// PNG and saves it as <sha256>.png. Unknown formats are rejected.
func (s *Store) Put(_ context.Context, _ string, data []byte) (string, error) {
	src, format, err := image.Decode(strings.NewReader(string(data)))
	if err != nil {
		return "", fmt.Errorf("%w: %v", mediadomain.ErrUnsupported, err)
	}
	if format != "png" && format != "jpeg" && format != "gif" {
		return "", mediadomain.ErrUnsupported
	}

	thumb := resizeLongestSide(src, mediadomain.ThumbMaxSide)
	sum := sha256.Sum256(thumb.(*image.RGBA).Pix)
	name := hex.EncodeToString(sum[:8]) + ".png"

	path := filepath.Join(s.dir, name)
	// Write via temp+rename for atomicity.
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", fmt.Errorf("create file: %w", err)
	}
	if err := png.Encode(f, thumb); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", fmt.Errorf("encode png: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("close file: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", fmt.Errorf("rename file: %w", err)
	}
	return name, nil
}

func (s *Store) Open(_ context.Context, name string) ([]byte, error) {
	// Path traversal guard: only bare file names are allowed.
	if name == "" || strings.ContainsAny(name, "/\\") || strings.Contains(name, "..") {
		return nil, errors.New("bad file name")
	}
	return os.ReadFile(filepath.Join(s.dir, name))
}

// resizeLongestSide scales the image down so the longest side fits maxSide
// (never upscales); x/image/draw kernels for decent quality.
func resizeLongestSide(src image.Image, maxSide int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	longest := max(w, h)
	if longest <= maxSide {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		xdraw.Draw(dst, dst.Bounds(), src, b.Min, imgdraw.Src)
		return dst
	}
	scale := float64(maxSide) / float64(longest)
	nw, nh := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, imgdraw.Src, nil)
	return dst
}

var _ media.Store = (*Store)(nil)
