// Package config declares the catalog service's environment contract.
package config

import (
	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8081"`
	GRPCAddr string `env:"GRPC_ADDR" envDefault:":50051"`

	PGDSN      string `env:"PG_DSN" envDefault:"postgres://hm:hm-dev-password@localhost:5432/catalog?sslmode=disable"`
	PGMaxConns int32  `env:"PG_MAX_CONNS" envDefault:"8"`
}

func Load() Config {
	return config.MustParse[Config]()
}
