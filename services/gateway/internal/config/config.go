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
	CheckoutAddr string `env:"CHECKOUT_GRPC_ADDR" envDefault:"localhost:50053"`

	UpstreamTimeout time.Duration `env:"CATALOG_TIMEOUT" envDefault:"2s"`
	// Checkout runs the whole saga downstream: allow it more time.
	CheckoutTimeout time.Duration `env:"CHECKOUT_TIMEOUT" envDefault:"10s"`
	RequestTimeout  time.Duration `env:"REQUEST_TIMEOUT" envDefault:"15s"`
	MaxConcurrent   int           `env:"MAX_CONCURRENT_REQUESTS" envDefault:"256"`
}

func Load() Config {
	return config.MustParse[Config]()
}
