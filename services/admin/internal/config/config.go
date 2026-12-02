// Package config declares the admin service's environment contract.
package config

import (
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8089"`
	GRPCAddr string `env:"GRPC_ADDR" envDefault:":50059"`

	CheckoutGRPCAddr     string        `env:"CHECKOUT_GRPC_ADDR" envDefault:"localhost:50053"`
	InventoryGRPCAddr    string        `env:"INVENTORY_GRPC_ADDR" envDefault:"localhost:50052"`
	NotificationsGRPCAddr string        `env:"NOTIFICATIONS_GRPC_ADDR" envDefault:"localhost:50054"`
	UpstreamTimeout      time.Duration `env:"UPSTREAM_TIMEOUT" envDefault:"5s"`
}

func Load() Config {
	return config.MustParse[Config]()
}
