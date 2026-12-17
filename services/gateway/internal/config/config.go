// Package config declares the gateway's environment contract.
package config

import (
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr      string   `env:"HTTP_ADDR" envDefault:":8080"`
	CatalogAddr   string   `env:"CATALOG_GRPC_ADDR" envDefault:"localhost:50051"`
	CheckoutAddr  string   `env:"CHECKOUT_GRPC_ADDR" envDefault:"localhost:50053"`
	CartAddr      string   `env:"CART_GRPC_ADDR" envDefault:"localhost:50055"`
	AuthAddr      string   `env:"AUTH_GRPC_ADDR" envDefault:"localhost:50056"`
	AdminAddr     string   `env:"ADMIN_GRPC_ADDR" envDefault:"localhost:50059"`
	ReviewsAddr   string   `env:"REVIEWS_GRPC_ADDR" envDefault:"localhost:50058"`
	AssistantAddr string   `env:"GATEWAY_ASSISTANT_ADDR" envDefault:"localhost:50061"`
	CORSOrigins   []string `env:"CORS_ORIGINS" envSeparator:"," envDefault:"http://localhost:3000,http://localhost:3001,http://127.0.0.1:3000"`

	// Shared HS256 secret with hm.auth; empty disables the identity and
	// admin routes entirely (guest-only storefront).
	JWTSecret string `env:"JWT_SECRET" envDefault:""`

	UpstreamTimeout time.Duration `env:"CATALOG_TIMEOUT" envDefault:"2s"`
	// Checkout runs the whole saga downstream: allow it more time.
	CheckoutTimeout time.Duration `env:"CHECKOUT_TIMEOUT" envDefault:"10s"`
	// One assistant chat turn (SSE lives that long).
	AssistantTurnTimeout time.Duration `env:"GATEWAY_ASSISTANT_TURN_TIMEOUT" envDefault:"60s"`
	RequestTimeout  time.Duration `env:"REQUEST_TIMEOUT" envDefault:"15s"`
	MaxConcurrent   int           `env:"MAX_CONCURRENT_REQUESTS" envDefault:"256"`
}

func Load() Config {
	return config.MustParse[Config]()
}
