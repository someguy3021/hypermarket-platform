// Package config declares the inference gateway's environment contract.
//
// The gateway routes model aliases (hm.t1, hm.t2, hm.embed, hm.judge) to
// OpenAI-compatible upstreams. Two JSON env vars carry the routing table so
// the service stays env-only like every other Hypermarket service:
//
//	INFERENCE_UPSTREAMS = {"llamacpp":{"base_url":"http://gpu-host:8080"},
//	                       "vllm":{"base_url":"http://gpu-host:8001","api_key_env":"VLLM_API_KEY"},
//	                       "openrouter":{"base_url":"https://openrouter.ai/api/v1","api_key_env":"OPENROUTER_API_KEY"}}
//	INFERENCE_ALIASES   = {"hm.t1":{"upstream":"llamacpp","model":"dory-4b","budget_tokens":2048},
//	                       "hm.t2":{"upstream":"vllm","model":"qwen4-35b-a3b","budget_tokens":8192,
//	                                "fallback_upstream":"openrouter","fallback_model":"qwen/qwen4-35b-a3b"}}
//
// An empty routing table is legal: every alias then answers 503 and callers
// degrade (the assistant falls back to T0) — graceful degradation is the
// established platform pattern.
package config

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	// HTTP hosts probes, /metrics and the OpenAI-compatible /v1 surface.
	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8091"`

	// Per-call ceiling for one upstream request (alias rules may tighten it).
	UpstreamTimeout time.Duration `env:"UPSTREAM_TIMEOUT" envDefault:"60s"`

	// Upstream routing table (name -> connection) and alias table
	// (model alias -> upstream + model + budget + fallback). JSON, see
	// the package comment for the shape.
	UpstreamsJSON string `env:"INFERENCE_UPSTREAMS" envDefault:"{}"`
	AliasesJSON   string `env:"INFERENCE_ALIASES" envDefault:"{}"`
}

// Upstream is one OpenAI-compatible endpoint connection.
type Upstream struct {
	BaseURL string `json:"base_url"`
	// APIKeyEnv names the env var holding the bearer token; empty means the
	// upstream needs no auth (typical for cluster-internal serving).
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

// Routing is the parsed routing table.
type Routing struct {
	Upstreams map[string]Upstream
	Aliases   map[string]AliasRule
}

// Routing parses and validates the JSON env payloads.
func (c Config) Routing() (Routing, error) {
	r := Routing{
		Upstreams: map[string]Upstream{},
		Aliases:   map[string]AliasRule{},
	}
	if err := json.Unmarshal([]byte(c.UpstreamsJSON), &r.Upstreams); err != nil {
		return Routing{}, fmt.Errorf("config: INFERENCE_UPSTREAMS: %w", err)
	}
	if err := json.Unmarshal([]byte(c.AliasesJSON), &r.Aliases); err != nil {
		return Routing{}, fmt.Errorf("config: INFERENCE_ALIASES: %w", err)
	}
	for alias, rule := range r.Aliases {
		if _, ok := r.Upstreams[rule.Upstream]; !ok {
			return Routing{}, fmt.Errorf("config: alias %q points to unknown upstream %q", alias, rule.Upstream)
		}
		if rule.Model == "" {
			return Routing{}, fmt.Errorf("config: alias %q has no model", alias)
		}
		if rule.FallbackUpstream != "" {
			if _, ok := r.Upstreams[rule.FallbackUpstream]; !ok {
				return Routing{}, fmt.Errorf("config: alias %q fallback points to unknown upstream %q", alias, rule.FallbackUpstream)
			}
			if rule.FallbackModel == "" {
				return Routing{}, fmt.Errorf("config: alias %q fallback has no model", alias)
			}
		}
	}
	return r, nil
}

func Load() Config {
	return config.MustParse[Config]()
}
