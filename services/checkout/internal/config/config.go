// Package config declares the checkout service's environment contract.
package config

import (
	"strings"
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8083"`
	GRPCAddr string `env:"GRPC_ADDR" envDefault:":50053"`

	CatalogGRPCAddr   string        `env:"CATALOG_GRPC_ADDR" envDefault:"localhost:50051"`
	InventoryGRPCAddr string        `env:"INVENTORY_GRPC_ADDR" envDefault:"localhost:50052"`
	PaymentsGRPCAddr  string        `env:"PAYMENTS_GRPC_ADDR" envDefault:"localhost:50057"`
	AdminGRPCAddr     string        `env:"ADMIN_GRPC_ADDR" envDefault:"localhost:50059"`
	UpstreamTimeout   time.Duration `env:"UPSTREAM_TIMEOUT" envDefault:"3s"`

	PGDSN      string `env:"PG_DSN" envDefault:"postgres://hm:hm-dev-password@localhost:5432/orders?sslmode=disable"`
	PGMaxConns int32  `env:"PG_MAX_CONNS" envDefault:"8"`

	// Outbox relay: BROKER_TYPE picks the event-bus engine (kafka | nats;
	// kafka also serves the Kafka-API engines redpanda/nisshi). Empty
	// KAFKA_BROKERS (kafka) or empty NATS_URL (nats) disables publishing
	// (events stay in the outbox table until the broker is available).
	BrokerType    string        `env:"BROKER_TYPE" envDefault:"kafka"`
	KafkaBrokers  string        `env:"KAFKA_BROKERS" envDefault:""`
	NATSURL       string        `env:"NATS_URL" envDefault:""`
	OrdersTopic   string        `env:"ORDERS_KAFKA_TOPIC" envDefault:"hm.orders.events"`
	RelayInterval time.Duration `env:"OUTBOX_RELAY_INTERVAL" envDefault:"500ms"`
	RelayBatch    int           `env:"OUTBOX_RELAY_BATCH" envDefault:"100"`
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
