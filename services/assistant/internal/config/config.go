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

	// Ceiling for one full chat turn (tool passes included).
	TurnTimeout time.Duration `env:"ASSISTANT_TURN_TIMEOUT" envDefault:"20s"`
}

func Load() Config {
	return config.MustParse[Config]()
}
