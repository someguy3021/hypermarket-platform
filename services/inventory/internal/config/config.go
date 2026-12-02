// Package config declares the inventory service's environment contract.
package config

import (
	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8082"`
	GRPCAddr string `env:"GRPC_ADDR" envDefault:":50052"`

	PGDSN      string `env:"PG_DSN" envDefault:"postgres://hm:hm-dev-password@localhost:5432/inventory?sslmode=disable"`
	PGMaxConns int32  `env:"PG_MAX_CONNS" envDefault:"8"`
}

func Load() Config {
	return config.MustParse[Config]()
}
