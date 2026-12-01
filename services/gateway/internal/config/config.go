// Package config declares the gateway's environment contract.
package config

import (
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr    string `env:"HTTP_ADDR" envDefault:":8080"`
	CatalogAddr string `env:"CATALOG_GRPC_ADDR" envDefault:"localhost:50051"`

	UpstreamTimeout time.Duration `env:"CATALOG_TIMEOUT" envDefault:"2s"`
	RequestTimeout  time.Duration `env:"REQUEST_TIMEOUT" envDefault:"5s"`
	MaxConcurrent   int           `env:"MAX_CONCURRENT_REQUESTS" envDefault:"256"`
}

func Load() Config {
	return config.MustParse[Config]()
}
