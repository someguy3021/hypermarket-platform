// Package gateway is the application layer of the inference service:
// resolving model aliases to upstreams, clamping budgets and recording
// usage. It knows the OpenAI-compatible wire shapes only as opaque JSON —
// the transport adapters own the HTTP surface.
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"time"

	inferencecfg "github.com/someguy3021/hypermarket-platform/services/inference/internal/config"
)

// ErrUnknownAlias means the request named a model the routing table does not
// know; transports map it to 404 (OpenAI-style model not found).
var ErrUnknownAlias = errors.New("gateway: unknown model alias")

// ErrUpstreamUnavailable means the primary upstream (and any fallback)
// failed; transports map it to 503 so callers degrade.
var ErrUpstreamUnavailable = errors.New("gateway: upstream unavailable")

// Target is one resolved upstream attempt: where to call and what model to
// ask for.
type Target struct {
	Name    string // upstream name, for metrics
	BaseURL string
	APIKey  string
	Model   string
}

// Attempt is one element of the resolution chain: primary target first,
// optional fallback target second.
type Attempt struct {
	Primary  Target
	Fallback *Target
	Budget   Budget
	Timeout  time.Duration
}

// Budget carries the alias token clamp for one request.
type Budget struct {
	MaxTokens int // 0 = do not clamp
}

// Service orchestrates routing.
type Service struct {
	routing inferencecfg.Routing
	timeout time.Duration
	log     *slog.Logger
	metrics *Metrics
}

func NewService(routing inferencecfg.Routing, timeout time.Duration, log *slog.Logger) *Service {
	return &Service{routing: routing, timeout: timeout, log: log, metrics: NewMetrics()}
}

// Metrics exposes the service's counters for tests and registration.
func (s *Service) Metrics() *Metrics { return s.metrics }

// Resolve builds the attempt chain for one alias. The API key is read from
// the env var named by the upstream config at call time — keys never live
// in config files or logs.
func (s *Service) Resolve(ctx context.Context, alias string) (Attempt, error) {
	rule, ok := s.routing.Aliases[alias]
	if !ok {
		return Attempt{}, fmt.Errorf("%w: %q", ErrUnknownAlias, alias)
	}

	attempt := Attempt{
		Budget:  Budget{MaxTokens: rule.BudgetTokens},
		Timeout: s.timeout,
	}

	primary, err := s.target(ctx, rule.Upstream, rule.Model)
	if err != nil {
		return Attempt{}, err
	}
	attempt.Primary = primary

	if rule.FallbackUpstream != "" {
		fb, err := s.target(ctx, rule.FallbackUpstream, rule.FallbackModel)
		if err != nil {
			return Attempt{}, err
		}
		attempt.Fallback = &fb
	}
	return attempt, nil
}

func (s *Service) target(_ context.Context, upstreamName, model string) (Target, error) {
	up, ok := s.routing.Upstreams[upstreamName]
	if !ok {
		return Target{}, fmt.Errorf("%w: upstream %q missing", ErrUnknownAlias, upstreamName)
	}
	t := Target{Name: upstreamName, BaseURL: up.BaseURL, Model: model}
	if up.APIKeyEnv != "" {
		t.APIKey = os.Getenv(up.APIKeyEnv)
		if t.APIKey == "" {
			s.log.Warn("upstream api key env is empty", "upstream", upstreamName, "env", up.APIKeyEnv)
		}
	}
	return t, nil
}

// ClampBudget rewrites max_tokens in the request body when the alias budget
// is tighter than the caller asked for. The body is otherwise passed through
// byte-for-byte (unknown fields preserved).
func (s *Service) ClampBudget(budget Budget, body []byte) ([]byte, error) {
	if budget.MaxTokens <= 0 || len(body) == 0 {
		return body, nil
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("gateway: request body is not JSON: %w", err)
	}
	if raw, ok := payload["max_tokens"]; ok {
		var asked int64
		if err := json.Unmarshal(raw, &asked); err == nil && asked <= int64(budget.MaxTokens) {
			return body, nil
		}
	}
	payload["max_tokens"] = json.RawMessage(fmt.Sprintf("%d", budget.MaxTokens))
	out, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("gateway: clamp budget: %w", err)
	}
	return out, nil
}

// Track records one completed upstream attempt.
func (s *Service) Track(ctx context.Context, alias, upstream string, code int, latency time.Duration, usage Usage) {
	s.metrics.Observe(ctx, alias, upstream, code, latency, usage)
	if usage.TotalTokens > 0 {
		s.log.DebugContext(ctx, "usage", "alias", alias, "upstream", upstream,
			"input", usage.InputTokens, "output", usage.OutputTokens)
	}
}

// Usage mirrors the OpenAI usage object.
type Usage struct {
	InputTokens  int `json:"prompt_tokens"`
	OutputTokens int `json:"completion_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

// ParseUsage extracts the usage object from a non-streaming response body.
func ParseUsage(body []byte) (Usage, bool) {
	var payload struct {
		Usage *Usage `json:"usage"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.Usage == nil {
		return Usage{}, false
	}
	return *payload.Usage, true
}

// ParseStreamUsage scans one SSE data line for the terminal usage chunk
// (stream_options.include_usage). Everything else is ignored.
func ParseStreamUsage(line string) (Usage, bool) {
	rest, ok := strings.CutPrefix(line, "data:")
	if !ok {
		return Usage{}, false
	}
	payload := strings.TrimSpace(rest)
	if payload == "" || payload == "[DONE]" {
		return Usage{}, false
	}
	usage, ok := ParseUsage([]byte(payload))
	return usage, ok
}

// Models lists the alias ids for GET /v1/models.
func (s *Service) Models() []string {
	out := make([]string, 0, len(s.routing.Aliases))
	for alias := range s.routing.Aliases {
		out = append(out, alias)
	}
	// Deterministic order for tests and humans.
	sort.Strings(out)
	return out
}
