// Package config declares the assistant service's environment contract.
package config

import (
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8090"`
	GRPCAddr string `env:"GRPC_ADDR" envDefault:":50061"`

	InferenceURL  string `env:"ASSISTANT_INFERENCE_URL" envDefault:"http://localhost:8091"`
	CatalogAddr   string `env:"ASSISTANT_CATALOG_ADDR" envDefault:"localhost:50051"`
	InventoryAddr string `env:"ASSISTANT_INVENTORY_ADDR" envDefault:"localhost:50052"`

	// Ceiling for one downstream catalog/inventory call.
	UpstreamTimeout time.Duration `env:"ASSISTANT_UPSTREAM_TIMEOUT" envDefault:"3s"`
	// Ceiling for one LLM call (the inference gateway applies its own).
	LLMTimeout time.Duration `env:"ASSISTANT_LLM_TIMEOUT" envDefault:"45s"`
	// Ceiling for one full chat turn (tool passes included).
	TurnTimeout time.Duration `env:"ASSISTANT_TURN_TIMEOUT" envDefault:"30s"`

	// Session history TTL and window.
	SessionTTL         time.Duration `env:"ASSISTANT_SESSION_TTL" envDefault:"30m"`
	SessionMaxMessages int           `env:"ASSISTANT_SESSION_MAX_MESSAGES" envDefault:"20"`
}

func Load() Config {
	return config.MustParse[Config]()
}
