// Package config declares the checkout service's environment contract.
package config

import (
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8083"`
	GRPCAddr string `env:"GRPC_ADDR" envDefault:":50053"`

	CatalogGRPCAddr   string        `env:"CATALOG_GRPC_ADDR" envDefault:"localhost:50051"`
	InventoryGRPCAddr string        `env:"INVENTORY_GRPC_ADDR" envDefault:"localhost:50052"`
	UpstreamTimeout   time.Duration `env:"UPSTREAM_TIMEOUT" envDefault:"3s"`

	// 0..1 share of declined authorizations; makes the saga's compensation
	// branch reproducible in demos (blueprint DoD: fail-branch is a must).
	PaymentFailureRate float64 `env:"PAYMENT_FAILURE_RATE" envDefault:"0"`

	PGDSN      string `env:"PG_DSN" envDefault:"postgres://hm:hm-dev-password@localhost:5432/orders?sslmode=disable"`
	PGMaxConns int32  `env:"PG_MAX_CONNS" envDefault:"8"`
}

func Load() Config {
	return config.MustParse[Config]()
}
