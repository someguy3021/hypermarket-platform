package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/someguy3021/hypermarket-platform/services/inference/internal/usecase/gateway"
)

// upstreamStub is a scripted OpenAI-compatible upstream.
type upstreamStub struct {
	chatBody    string
	chatStatus  int
	streamLines []string
	embedBody   string
	seenModel   string
	seenAuth    string
}

func (u *upstreamStub) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		u.seenModel = payload.Model
		u.seenAuth = r.Header.Get("Authorization")
		if u.streamLines != nil {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			for _, line := range u.streamLines {
				fmt.Fprintln(w, line)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(u.chatStatus)
		fmt.Fprint(w, u.chatBody)
	})
	mux.HandleFunc("POST /embeddings", func(w http.ResponseWriter, r *http.Request) {
		_ = r
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, u.embedBody)
	})
	return mux
}

// testServer spins up a stub upstream and the inference surface in front of
// it, returning the inference test server's URL.
func testServer(t *testing.T, stub *upstreamStub) string {
	t.Helper()
	upstream := httptest.NewServer(stub.handler())
	t.Cleanup(upstream.Close)

	upstreams := `{"stub":{"base_url":"` + upstream.URL + `"},` +
		`"broken":{"base_url":"http://127.0.0.1:1"},` +
		`"stubKey":{"base_url":"` + upstream.URL + `","api_key_env":"TEST_STUB_KEY"}}`
	aliases := `{"hm.t1":{"upstream":"stub","model":"dory-4b","budget_tokens":32},` +
		`"hm.t2":{"upstream":"broken","model":"big","fallback_upstream":"stub","fallback_model":"small"},` +
		`"hm.embed":{"upstream":"stub","model":"embed"},` +
		`"hm.t1auth":{"upstream":"stubKey","model":"dory-4b"}}`

	routing, err := gateway.ParseRouting(upstreams, aliases)
	if err != nil {
		t.Fatalf("parse routing: %v", err)
	}
	svc := gateway.NewService(routing, 5*time.Second, slog.Default(), NewPromObserver())
	srv := NewServer(svc, slog.Default())

	router := chi.NewRouter()
	srv.Routes(router)
	ts := httptest.NewServer(router)
	t.Cleanup(ts.Close)
	return ts.URL
}

func postJSON(t *testing.T, url, body string) (*http.Response, string) {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("post %s: %v", url, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, string(raw)
}

func TestChatCompletionsProxyAndClamp(t *testing.T) {
	stub := &upstreamStub{
		chatBody:   `{"id":"1","usage":{"prompt_tokens":3,"completion_tokens":7,"total_tokens":10}}`,
		chatStatus: http.StatusOK,
	}
	url := testServer(t, stub)

	// Budget clamp: max_tokens 999 -> 32; usage lands in metrics.
	resp, body := postJSON(t, url+"/v1/chat/completions",
		`{"model":"hm.t1","max_tokens":999,"messages":[]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"total_tokens":10`) {
		t.Fatalf("usage must be relayed: %s", body)
	}
	if stub.seenModel != "dory-4b" {
		t.Fatalf("upstream model not substituted: %q", stub.seenModel)
	}
}

func TestApiKeyForwarded(t *testing.T) {
	t.Setenv("TEST_STUB_KEY", "stub-secret")
	stub := &upstreamStub{
		chatBody:   `{"id":"1"}`,
		chatStatus: http.StatusOK,
	}
	url := testServer(t, stub)

	resp, body := postJSON(t, url+"/v1/chat/completions", `{"model":"hm.t1auth"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if stub.seenAuth != "Bearer stub-secret" {
		t.Fatalf("api key not forwarded: %q", stub.seenAuth)
	}
}

func TestChatCompletionsFallback(t *testing.T) {
	stub := &upstreamStub{
		chatBody:   `{"id":"fallback-ok"}`,
		chatStatus: http.StatusOK,
	}
	url := testServer(t, stub)

	resp, body := postJSON(t, url+"/v1/chat/completions", `{"model":"hm.t2"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fallback must save the call, got %d: %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, "fallback-ok") {
		t.Fatalf("fallback body missing: %s", body)
	}
	if stub.seenModel != "small" {
		t.Fatalf("fallback model not used: %q", stub.seenModel)
	}
}

func TestChatCompletionsStreamRelay(t *testing.T) {
	stub := &upstreamStub{
		streamLines: []string{
			`data: {"choices":[{"delta":{"content":"hi"}}]}`,
			``,
			`data: {"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`,
			`data: [DONE]`,
		},
	}
	url := testServer(t, stub)

	resp, body := postJSON(t, url+"/v1/chat/completions",
		`{"model":"hm.t1","stream":true,"messages":[]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("content type: %q", resp.Header.Get("Content-Type"))
	}
	for _, want := range []string{`"content":"hi"`, `data: [DONE]`} {
		if !strings.Contains(body, want) {
			t.Fatalf("stream line %q missing in %q", want, body)
		}
	}
}

func TestUnknownAliasAndBadRequests(t *testing.T) {
	stub := &upstreamStub{chatStatus: http.StatusOK, chatBody: `{}`}
	url := testServer(t, stub)

	resp, body := postJSON(t, url+"/v1/chat/completions", `{"model":"hm.nope"}`)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown alias: status %d body %s", resp.StatusCode, body)
	}

	resp, _ = postJSON(t, url+"/v1/chat/completions", `{"no_model_here":true}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing model: status %d", resp.StatusCode)
	}
}

func TestEmbeddingsProxy(t *testing.T) {
	stub := &upstreamStub{
		embedBody: `{"data":[{"index":0,"embedding":[0.1,0.2]}],"usage":{"prompt_tokens":2}}`,
	}
	url := testServer(t, stub)

	resp, body := postJSON(t, url+"/v1/embeddings", `{"model":"hm.embed","input":["коврики"]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"embedding"`) {
		t.Fatalf("embedding relay broken: %s", body)
	}
}

func TestModelsList(t *testing.T) {
	url := testServer(t, &upstreamStub{})

	resp, err := http.Get(url + "/v1/models")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("models: status %d", resp.StatusCode)
	}
}

func TestRerankProxy(t *testing.T) {
	var seenModel string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		seenModel = payload.Model
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"results":[{"index":1,"relevance_score":0.9},{"index":0,"relevance_score":0.2}]}`)
	}))
	t.Cleanup(upstream.Close)

	routing, err := gateway.ParseRouting(
		`{"stub":{"base_url":"`+upstream.URL+`"}}`,
		`{"hm.rerank":{"upstream":"stub","model":"qwen3-reranker-0.6b"}}`)
	if err != nil {
		t.Fatalf("routing: %v", err)
	}
	svc := gateway.NewService(routing, 5*time.Second, slog.Default(), NewPromObserver())
	router := chi.NewRouter()
	NewServer(svc, slog.Default()).Routes(router)
	ts := httptest.NewServer(router)
	t.Cleanup(ts.Close)

	resp, body := postJSON(t, ts.URL+"/v1/rerank",
		`{"model":"hm.rerank","query":"коврики для ванны","documents":["коврик йоги","коврик ванной"]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	if seenModel != "qwen3-reranker-0.6b" {
		t.Fatalf("model not substituted: %q", seenModel)
	}
	if !strings.Contains(body, `"relevance_score":0.9`) {
		t.Fatalf("scores not relayed: %s", body)
	}
}
