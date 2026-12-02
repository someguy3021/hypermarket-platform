// Package config declares the payments service's environment contract.
package config

import (
	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8087"`
	GRPCAddr string `env:"GRPC_ADDR" envDefault:":50057"`

	// Simulated gateway behaviour; the webhook path and the DB guards are
	// production-shaped, this knob only tunes the fake.
	PaymentDeclineRate float64 `env:"PAYMENT_DECLINE_RATE" envDefault:"0"`
	PaymentFlakeRate   float64 `env:"PAYMENT_FLAKE_RATE" envDefault:"0.1"`

	// HMAC secret the (simulated) gateway signs webhooks with.
	WebhookSecret string `env:"WEBHOOK_SECRET" envDefault:"hm-demo-webhook-secret"`

	PGDSN      string `env:"PG_DSN" envDefault:"postgres://hm:hm-dev-password@localhost:5432/payments?sslmode=disable"`
	PGMaxConns int32  `env:"PG_MAX_CONNS" envDefault:"8"`
}

func Load() Config {
	return config.MustParse[Config]()
}
