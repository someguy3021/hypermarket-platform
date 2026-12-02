// Package config declares the auth service's environment contract.
package config

import (
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8086"`
	GRPCAddr string `env:"GRPC_ADDR" envDefault:":50056"`

	// HS256 signing secret, shared with the gateway (demo scope: one
	// namespace trusts one issuer; a real deployment uses asymmetric keys).
	JWTSecret string `env:"JWT_SECRET" envDefault:"hm-demo-secret-change-me"`
	AccessTTL time.Duration `env:"ACCESS_TTL" envDefault:"15m"`

	PGDSN      string `env:"PG_DSN" envDefault:"postgres://hm:hm-dev-password@localhost:5432/auth?sslmode=disable"`
	PGMaxConns int32  `env:"PG_MAX_CONNS" envDefault:"8"`
}

func Load() Config {
	return config.MustParse[Config]()
}
