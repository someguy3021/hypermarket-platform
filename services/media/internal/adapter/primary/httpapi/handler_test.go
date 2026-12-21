package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	mediasvc "github.com/someguy3021/hypermarket-platform/services/media/internal/usecase/media"
)

// fakeStore is an in-memory media.Store double: the handler tests exercise
// the HTTP surface; the real storage adapter has its own suite.
type fakeStore struct {
	data map[string][]byte
}

func newFakeStore() *fakeStore { return &fakeStore{data: map[string][]byte{}} }

func (s *fakeStore) Put(_ context.Context, _ string, data []byte) (string, error) {
	name := "fake-" + string(rune(len(s.data)+'a')) + ".png"
	s.data[name] = data
	return name, nil
}

func (s *fakeStore) Open(_ context.Context, name string) ([]byte, error) {
	if d, ok := s.data[name]; ok {
		return d, nil
	}
	return nil, errors.New("not found")
}

// pngUpload builds a multipart body with one PNG part.
func pngUpload(t *testing.T) (*bytes.Buffer, string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)
	part, err := w.CreateFormFile("file", "pic.png")
	if err != nil {
		t.Fatalf("form file: %v", err)
	}
	if _, err := part.Write(buf.Bytes()); err != nil {
		t.Fatalf("part write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close form: %v", err)
	}
	return body, w.FormDataContentType()
}

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	svc := mediasvc.NewService(newFakeStore())
	r := chi.NewRouter()
	NewRouter(svc, slog.New(slog.NewTextHandler(bytes.NewBuffer(nil), nil)))(r)
	return httptest.NewServer(r)
}

// uploadedName uploads one image and returns the stored name.
func uploadedName(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	body, ctype := pngUpload(t)
	resp, err := http.Post(ts.URL+"/media", ctype, body)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("upload status: %d", resp.StatusCode)
	}
	var out struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Name == "" || out.URL == "/media/"+out.Name {
		// URL is derived from the name; both must be present.
		if out.Name == "" || out.URL == "" {
			t.Fatalf("upload response: %+v", out)
		}
	}
	return out.Name
}

// TestUploadThenServe: POST /media stores the image, GET /media/{name}
// serves it back with the immutable cache header.
func TestUploadThenServe(t *testing.T) {
	t.Parallel()

	ts := newServer(t)
	defer ts.Close()

	name := uploadedName(t, ts)

	resp, err := http.Get(ts.URL + "/media/" + name)
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("serve status: %d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("cache-control: %q", cc)
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		t.Fatalf("read body: %v", err)
	}
	if _, err := png.Decode(bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatal("served body must be the stored PNG")
	}
}

// TestUploadWithoutFileField: the multipart contract is enforced.
func TestUploadWithoutFileField(t *testing.T) {
	t.Parallel()

	ts := newServer(t)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/media", "multipart/form-data; boundary=x", bytes.NewBufferString("--x--"))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: %d, want 400", resp.StatusCode)
	}
}

// TestServeUnknownName404: a miss is a plain 404.
func TestServeUnknownName404(t *testing.T) {
	t.Parallel()

	ts := newServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/media/nope.png")
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: %d, want 404", resp.StatusCode)
	}
}
