// Package httpapi is the media primary adapter: multipart upload + file
// serving. HTTP-native — media has no gRPC contract.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path"

	"github.com/go-chi/chi/v5"

	"github.com/someguy3021/hypermarket-platform/services/media/internal/domain/media"
	mediasvc "github.com/someguy3021/hypermarket-platform/services/media/internal/usecase/media"
)

type handlers struct {
	svc *mediasvc.Service
	log *slog.Logger
}

// NewRouter mounts POST /media (multipart "file") and GET /media/{name}.
func NewRouter(svc *mediasvc.Service, log *slog.Logger) func(chi.Router) {
	h := &handlers{svc: svc, log: log}
	return func(r chi.Router) {
		r.Post("/media", h.upload)
		r.Get("/media/{name}", h.serve)
	}
}

func (h *handlers) upload(w http.ResponseWriter, r *http.Request) {
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "multipart field 'file' is required")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, "cannot read upload")
		return
	}

	name, err := h.svc.Upload(r.Context(), path.Base(header.Filename), data)
	if errors.Is(err, media.ErrInvalid) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		h.log.Error("upload failed", "error", err)
		writeError(w, http.StatusInternalServerError, "upload failed")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"name": name,
		"url":  "/media/" + name,
	})
}

func (h *handlers) serve(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	data, err := h.svc.Open(r.Context(), name)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(data)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
