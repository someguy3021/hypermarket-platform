// Package config declares the cart service's environment contract.
package config

import (
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8085"`
	GRPCAddr string `env:"GRPC_ADDR" envDefault:":50055"`

	RedisAddr   string        `env:"REDIS_ADDR" envDefault:"localhost:6379"`
	CartTTL     time.Duration `env:"CART_TTL" envDefault:"168h"` // 7 days
}

func Load() Config {
	return config.MustParse[Config]()
}
