package gateway

import (
	"encoding/json"
	"fmt"
)

// Routing is the inference routing table: which OpenAI-compatible upstreams
// exist and which model aliases point where. The table arrives as two JSON
// env payloads (INFERENCE_UPSTREAMS / INFERENCE_ALIASES) and is parsed here —
// the use case owns the routing vocabulary, the config package only carries
// the raw strings.
type Routing struct {
	Upstreams map[string]Upstream
	Aliases   map[string]AliasRule
}

// Upstream is one OpenAI-compatible endpoint connection.
type Upstream struct {
	BaseURL string `json:"base_url"`
	// APIKeyEnv names the env var holding the bearer token; empty means the
	// upstream needs no auth (typical for cluster-internal serving). The
	// transport adapter resolves the env var at call time — keys never live
	// in config or logs.
	APIKeyEnv string `json:"api_key_env,omitempty"`
}

// AliasRule maps one model alias to an upstream and its budget.
type AliasRule struct {
	Upstream string `json:"upstream"`
	Model    string `json:"model"`
	// BudgetTokens clamps max_tokens on chat completions; 0 = unlimited.
	BudgetTokens int `json:"budget_tokens,omitempty"`
	// FallbackUpstream/FallbackModel are used once when the primary upstream
	// fails (network error or 5xx).
	FallbackUpstream string `json:"fallback_upstream,omitempty"`
	FallbackModel    string `json:"fallback_model,omitempty"`
}

// ParseRouting validates the JSON payloads into a Routing. An empty table is
// legal: every alias then answers 503 and callers degrade (the assistant
// falls back to T0) — graceful degradation is the platform pattern.
func ParseRouting(upstreamsJSON, aliasesJSON string) (Routing, error) {
	r := Routing{
		Upstreams: map[string]Upstream{},
		Aliases:   map[string]AliasRule{},
	}
	if err := json.Unmarshal([]byte(upstreamsJSON), &r.Upstreams); err != nil {
		return Routing{}, fmt.Errorf("gateway: INFERENCE_UPSTREAMS: %w", err)
	}
	if err := json.Unmarshal([]byte(aliasesJSON), &r.Aliases); err != nil {
		return Routing{}, fmt.Errorf("gateway: INFERENCE_ALIASES: %w", err)
	}
	for alias, rule := range r.Aliases {
		if _, ok := r.Upstreams[rule.Upstream]; !ok {
			return Routing{}, fmt.Errorf("gateway: alias %q points to unknown upstream %q", alias, rule.Upstream)
		}
		if rule.Model == "" {
			return Routing{}, fmt.Errorf("gateway: alias %q has no model", alias)
		}
		if rule.FallbackUpstream != "" {
			if _, ok := r.Upstreams[rule.FallbackUpstream]; !ok {
				return Routing{}, fmt.Errorf("gateway: alias %q fallback points to unknown upstream %q", alias, rule.FallbackUpstream)
			}
			if rule.FallbackModel == "" {
				return Routing{}, fmt.Errorf("gateway: alias %q fallback has no model", alias)
			}
		}
	}
	return r, nil
}
