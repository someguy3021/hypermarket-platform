// Package config declares the inference gateway's environment contract.
package config

import (
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	// HTTP hosts probes, /metrics and the OpenAI-compatible /v1 surface.
	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8091"`

	// Per-request ceiling for one upstream completion call.
	UpstreamTimeout time.Duration `env:"UPSTREAM_TIMEOUT" envDefault:"30s"`
}

func Load() Config {
	return config.MustParse[Config]()
}
