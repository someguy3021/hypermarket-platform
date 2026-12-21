// Package config declares the catalog service's environment contract.
package config

import (
	"strings"
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8081"`
	GRPCAddr string `env:"GRPC_ADDR" envDefault:":50051"`

	PGDSN      string `env:"PG_DSN" envDefault:"postgres://hm:hm-dev-password@localhost:5432/catalog?sslmode=disable"`
	PGMaxConns int32  `env:"PG_MAX_CONNS" envDefault:"8"`

	// Embeddings: OpenAI-compatible endpoint (the inference gateway's
	// /v1/embeddings). Empty disables the semantic half of hybrid search —
	// the service stays lexical-only (graceful degradation).
	EmbeddingsURL     string        `env:"CATALOG_EMBEDDINGS_URL" envDefault:""`
	EmbeddingsTimeout time.Duration `env:"CATALOG_EMBEDDINGS_TIMEOUT" envDefault:"10s"`
	// Embedding backfill loop cadence and batch size.
	EmbeddingBatch    int           `env:"CATALOG_EMBEDDING_BATCH" envDefault:"64"`
	EmbeddingInterval time.Duration `env:"CATALOG_EMBEDDING_INTERVAL" envDefault:"30s"`

	// L1 cache over the storefront hot path (in-process expirable LRU).
	// Disabled=false flips the whole cache off for A/B load runs without a
	// rebuild; the use case falls back to the origin on every read.
	CacheEnabled bool          `env:"CATALOG_CACHE_L1" envDefault:"true"`
	CacheTTL     time.Duration `env:"CATALOG_CACHE_TTL" envDefault:"15s"`
	CacheEntries int           `env:"CATALOG_CACHE_ENTRIES" envDefault:"4096"`

	// L2 shared cache (Redis/Valkey, the cache role's engines). Empty
	// address disables the layer; TTL runs longer than the L1 TTL by
	// design (L1 expires first, L2 saves the origin on a cold herd).
	CacheRedisAddr string        `env:"CATALOG_REDIS_ADDR" envDefault:""`
	CacheL2TTL     time.Duration `env:"CATALOG_CACHE_L2_TTL" envDefault:"60s"`

	// Product-change events (cache invalidation across replicas): the
	// event-bus role behind BROKER_TYPE (kafka | nats), same contract as
	// the checkout outbox relay. Empty broker list / NATS URL disables
	// publishing and subscribing — the L1 TTL covers invalidation.
	BrokerType   string `env:"BROKER_TYPE" envDefault:"kafka"`
	KafkaBrokers string `env:"KAFKA_BROKERS" envDefault:""`
	NATSURL      string `env:"NATS_URL" envDefault:""`
	EventsTopic  string `env:"CATALOG_EVENTS_TOPIC" envDefault:"hm.catalog.events"`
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

func Load() Config {
	return config.MustParse[Config]()
}
