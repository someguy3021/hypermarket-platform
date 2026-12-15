// Package httpapi is the inference gateway's primary adapter: the
// OpenAI-compatible HTTP surface (/v1/chat/completions, /v1/embeddings,
// /v1/models). Bodies are proxied essentially verbatim — the adapter adds
// alias routing, budget clamping, one fallback attempt, usage accounting
// and OpenAI-style error envelopes.
package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/someguy3021/hypermarket-platform/services/inference/internal/usecase/gateway"
)

// maxBodyBytes caps the proxied request body (chat payloads are small;
// 8 MiB is generous for any sane client).
const maxBodyBytes = 8 << 20

// Server implements the /v1 surface.
type Server struct {
	svc *gateway.Service
	hc  *http.Client
	log *slog.Logger
}

// NewServer wires the surface to the routing use case. The HTTP client has
// no global timeout — per-request ceilings come from the attempt's context.
func NewServer(svc *gateway.Service, log *slog.Logger) *Server {
	return &Server{
		svc: svc,
		hc:  &http.Client{},
		log: log,
	}
}

// Routes installs the /v1 handlers on the shared server router.
func (s *Server) Routes(r chi.Router) {
	r.Post("/v1/chat/completions", s.chatCompletions)
	r.Post("/v1/embeddings", s.embeddings)
	// Cohere-style rerank (llama.cpp --rerank / Qwen3-Reranker): query +
	// documents in, indexed relevance scores out.
	r.Post("/v1/rerank", s.rerank)
	r.Get("/v1/models", s.models)
}

// chatRequest peeks at only the fields the gateway needs; everything else
// passes through untouched.
type chatRequest struct {
	Model  string `json:"model"`
	Stream bool   `json:"stream"`
}

func (s *Server) chatCompletions(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "/chat/completions", true)
}

func (s *Server) embeddings(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "/embeddings", false)
}

func (s *Server) rerank(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "/rerank", false)
}

func (s *Server) models(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"data":   s.svc.Models(),
	})
}

// proxy performs the alias resolution, budget clamp, upstream attempt(s)
// and response relay for one call.
func (s *Server) proxy(w http.ResponseWriter, r *http.Request, path string, allowStream bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		s.fail(w, http.StatusBadRequest, "invalid_request_error", "unreadable request body")
		return
	}

	var peek chatRequest
	if err := json.Unmarshal(body, &peek); err != nil || peek.Model == "" {
		s.fail(w, http.StatusBadRequest, "invalid_request_error", "request must carry a \"model\" field")
		return
	}
	if peek.Stream && !allowStream {
		s.fail(w, http.StatusBadRequest, "invalid_request_error", "streaming is not supported on this endpoint")
		return
	}

	attempt, err := s.svc.Resolve(r.Context(), peek.Model)
	if err != nil {
		s.fail(w, http.StatusNotFound, "invalid_request_error", err.Error())
		return
	}
	body, err = s.svc.ClampBudget(attempt.Budget, body)
	if err != nil {
		s.fail(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), attempt.Timeout)
	defer cancel()

	start := time.Now()
	resp, upstreamName, err := s.attempt(ctx, attempt.Primary, path, body)
	primaryFailed := err != nil || resp.StatusCode >= 500
	if primaryFailed && attempt.Fallback != nil {
		// One fallback attempt on primary failure (transport error or 5xx);
		// the primary's metrics line is recorded first.
		s.track(r, peek.Model, upstreamName, respCodeOrError(resp, err), time.Since(start), gateway.Usage{})
		if err == nil {
			resp.Body.Close()
		}
		resp, upstreamName, err = s.attempt(ctx, *attempt.Fallback, path, body)
	}
	if err != nil {
		s.track(r, peek.Model, upstreamName, 0, time.Since(start), gateway.Usage{})
		s.fail(w, http.StatusServiceUnavailable, "api_error", "upstream unavailable")
		return
	}
	defer resp.Body.Close()

	if peek.Stream {
		usage := s.relayStream(w, resp)
		s.track(r, peek.Model, upstreamName, resp.StatusCode, time.Since(start), usage)
		return
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		s.fail(w, http.StatusBadGateway, "api_error", "upstream response truncated")
		return
	}
	usage, _ := gateway.ParseUsage(respBody)
	s.track(r, peek.Model, upstreamName, resp.StatusCode, time.Since(start), usage)

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBody)
}

// attempt performs one upstream call with the target's model substituted
// into the body. Transport errors surface as errors; HTTP status codes are
// passed through. The bearer token comes from the env var named by the
// upstream config, resolved at call time.
func (s *Server) attempt(ctx context.Context, t gateway.Target, path string, body []byte) (*http.Response, string, error) {
	payload, err := withModel(body, t.Model)
	if err != nil {
		return nil, t.Name, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.BaseURL+path, bytes.NewReader(payload))
	if err != nil {
		return nil, t.Name, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if t.APIKeyEnv != "" {
		if key := os.Getenv(t.APIKeyEnv); key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
	}
	resp, err := s.hc.Do(req)
	if err != nil {
		return nil, t.Name, fmt.Errorf("upstream %s: %w", t.Name, err)
	}
	return resp, t.Name, nil
}

// relayStream pipes the upstream SSE stream to the client verbatim while
// watching for the terminal usage chunk.
func (s *Server) relayStream(w http.ResponseWriter, resp *http.Response) gateway.Usage {
	var usage gateway.Usage
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(resp.StatusCode)

	flusher, canFlush := w.(http.Flusher)
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if u, ok := gateway.ParseStreamUsage(line); ok {
			usage = u
		}
		_, _ = fmt.Fprintln(w, line)
		if canFlush {
			flusher.Flush()
		}
	}
	return usage
}

func (s *Server) track(r *http.Request, alias, upstream string, code int, latency time.Duration, usage gateway.Usage) {
	s.svc.Track(r.Context(), alias, upstream, code, latency, usage)
}

// respCodeOrError maps a transport failure onto the metrics "error" bucket.
func respCodeOrError(resp *http.Response, err error) int {
	if err != nil {
		return 0
	}
	return resp.StatusCode
}

// withModel rewrites the "model" field to the target's model name, keeping
// every other body field byte-identical in meaning.
func withModel(body []byte, model string) ([]byte, error) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("request body is not JSON: %w", err)
	}
	payload["model"] = mustJSON(model)
	out, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("rewrite model: %w", err)
	}
	return out, nil
}

func mustJSON(v string) json.RawMessage {
	out, _ := json.Marshal(v)
	return out
}

func (s *Server) fail(w http.ResponseWriter, code int, typ, msg string) {
	writeJSON(w, code, map[string]any{
		"error": map[string]string{
			"message": msg,
			"type":    typ,
		},
	})
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}
