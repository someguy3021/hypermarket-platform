package localstore

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"testing"

	mediadomain "github.com/someguy3021/hypermarket-platform/services/media/internal/domain/media"
)

// pngBytes encodes a w×h opaque PNG — the test fixture.
func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("fixture encode: %v", err)
	}
	return buf.Bytes()
}

// TestPutStoresContentAddressedThumb: a real PNG lands as a resized
// <hash>.png (longest side clamped, never upscaled) and Open returns it.
func TestPutStoresContentAddressedThumb(t *testing.T) {
	t.Parallel()

	s, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	ctx := context.Background()

	name, err := s.Put(ctx, "photo.png", pngBytes(t, 1024, 300))
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	if name == "" || !bytes.HasSuffix([]byte(name), []byte(".png")) {
		t.Fatalf("name: %q", name)
	}

	data, err := s.Open(ctx, name)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("stored thumb must decode: %v", err)
	}
	if max(img.Bounds().Dx(), img.Bounds().Dy()) != mediadomain.ThumbMaxSide {
		t.Fatalf("longest side: got %d, want %d", max(img.Bounds().Dx(), img.Bounds().Dy()), mediadomain.ThumbMaxSide)
	}

	// Identical upload dedupes by content hash.
	name2, err := s.Put(ctx, "photo-again.png", pngBytes(t, 1024, 300))
	if err != nil || name2 != name {
		t.Fatalf("content addressing: (%q, %v), want %q", name2, err, name)
	}
}

// TestPutSmallImageIsNotUpscaled: a 8×8 thumb stays 8×8.
func TestPutSmallImageIsNotUpscaled(t *testing.T) {
	t.Parallel()

	s, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	name, err := s.Put(context.Background(), "tiny.png", pngBytes(t, 8, 8))
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	data, err := s.Open(context.Background(), name)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if img.Bounds().Dx() != 8 || img.Bounds().Dy() != 8 {
		t.Fatalf("upscaled: %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

// TestPutRejectsNonImage: garbage bytes must surface ErrUnsupported, not
// produce a file.
func TestPutRejectsNonImage(t *testing.T) {
	t.Parallel()

	s, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	if _, err := s.Put(context.Background(), "junk.png", []byte("not an image")); err == nil {
		t.Fatal("garbage upload must fail")
	}
}

// TestOpenGuardsPathTraversal: only bare file names reach the disk.
func TestOpenGuardsPathTraversal(t *testing.T) {
	t.Parallel()

	s, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	for _, bad := range []string{"", "../secret.txt", "a/b.png", `a\b.png`, ".."} {
		if _, err := s.Open(context.Background(), bad); err == nil {
			t.Fatalf("path %q must be rejected", bad)
		}
	}
}
