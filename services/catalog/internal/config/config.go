// Package config declares the catalog service's environment contract.
package config

import (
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
}

func Load() Config {
	return config.MustParse[Config]()
}
