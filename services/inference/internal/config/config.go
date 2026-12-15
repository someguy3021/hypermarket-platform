// Package config declares the inference gateway's environment contract.
//
// The gateway routes model aliases (hm.t1, hm.t2, hm.embed, hm.judge) to
// OpenAI-compatible upstreams. Two JSON env vars carry the routing table so
// the service stays env-only like every other Hypermarket service (see
// usecase/gateway.ParseRouting for the schema and the empty-table
// degradation semantics):
//
//	INFERENCE_UPSTREAMS = {"llamacpp":{"base_url":"http://gpu-host:8080"},
//	                       "vllm":{"base_url":"http://gpu-host:8001","api_key_env":"VLLM_API_KEY"},
//	                       "openrouter":{"base_url":"https://openrouter.ai/api/v1","api_key_env":"OPENROUTER_API_KEY"}}
//	INFERENCE_ALIASES   = {"hm.t1":{"upstream":"llamacpp","model":"dory-4b","budget_tokens":2048},
//	                       "hm.t2":{"upstream":"vllm","model":"qwen4-35b-a3b","budget_tokens":8192,
//	                                "fallback_upstream":"openrouter","fallback_model":"qwen/qwen4-35b-a3b"}}
package config

import (
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	// HTTP hosts probes, /metrics and the OpenAI-compatible /v1 surface.
	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8091"`

	// Per-call ceiling for one upstream request (alias rules may tighten it).
	UpstreamTimeout time.Duration `env:"UPSTREAM_TIMEOUT" envDefault:"60s"`

	// Raw routing-table payloads; parsed by the use case layer.
	UpstreamsJSON string `env:"INFERENCE_UPSTREAMS" envDefault:"{}"`
	AliasesJSON   string `env:"INFERENCE_ALIASES" envDefault:"{}"`
}

func Load() Config {
	return config.MustParse[Config]()
}
