// Package config declares the analytics service's environment contract.
package config

import (
	"strings"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8092"`
	GRPCAddr string `env:"GRPC_ADDR" envDefault:":50060"`

	PGDSN      string `env:"PG_DSN" envDefault:"postgres://hm:hm-dev-password@localhost:5432/analytics?sslmode=disable"`
	PGMaxConns int32  `env:"PG_MAX_CONNS" envDefault:"8"`

	// Event bus: BROKER_TYPE picks the engine (kafka | nats). An empty
	// KAFKA_BROKERS (kafka) or NATS_URL (nats) disables the consumer.
	BrokerType    string `env:"BROKER_TYPE" envDefault:"kafka"`
	KafkaBrokers  string `env:"KAFKA_BROKERS" envDefault:"localhost:9092"`
	NATSURL       string `env:"NATS_URL" envDefault:""`
	OrdersTopic   string `env:"ORDERS_KAFKA_TOPIC" envDefault:"hm.orders.events"`
	ConsumerGroup string `env:"ANALYTICS_CONSUMER_GROUP" envDefault:"hm-analytics"`
}

func Load() Config {
	return config.MustParse[Config]()
}

// KafkaBrokerList splits the comma-separated broker list.
func (c Config) KafkaBrokerList() []string {
	if c.KafkaBrokers == "" {
		return nil
	}
	parts := strings.Split(c.KafkaBrokers, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
