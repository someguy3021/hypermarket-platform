// Package config centralises environment-based configuration.
//
// Every service embeds Base into its own Config struct and parses it with
// MustParse, so all services share identical env semantics while keeping
// service-specific fields local.
package config

import (
	"time"

	"github.com/caarlos0/env/v11"
)

// Base holds settings shared by every Hypermarket service.
type Base struct {
	ServiceName     string        `env:"SERVICE_NAME" envDefault:"hm-service"`
	ServiceVersion  string        `env:"SERVICE_VERSION" envDefault:"dev"`
	LogLevel        string        `env:"LOG_LEVEL" envDefault:"info"`
	LogFormat       string        `env:"LOG_FORMAT" envDefault:"json"`
	OtelEndpoint    string        `env:"OTEL_EXPORTER_OTLP_ENDPOINT"`
	OtelSampleRatio float64       `env:"OTEL_TRACES_SAMPLER_ARG" envDefault:"1"`
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`
	GRPCReflection  bool          `env:"GRPC_REFLECTION" envDefault:"false"`
}

// MustParse parses the environment into T using struct tags and fails fast
// at boot on any misconfiguration. Only intended for process startup.
func MustParse[T any]() T {
	cfg, err := env.ParseAs[T]()
	if err != nil {
		panic("config: " + err.Error())
	}
	return cfg
}
