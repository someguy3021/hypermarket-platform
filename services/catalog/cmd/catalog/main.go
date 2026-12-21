// Command catalog is the composition root of the catalog service. It wires
// config, logging, tracing, the pgx pool, the use case and adapters together,
// and hosts everything in the shared server runtime.
//
// It also hosts the migration lifecycle step: `catalog migrate up|down|status`
// runs before the server starts (a separate one-shot container in compose,
// an initContainer in Kubernetes).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"

	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/pkg/eventbus"
	"github.com/someguy3021/hypermarket-platform/pkg/kafka"
	"github.com/someguy3021/hypermarket-platform/pkg/nats"
	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	pg "github.com/someguy3021/hypermarket-platform/pkg/postgres"
	"github.com/someguy3021/hypermarket-platform/pkg/server"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/adapter/primary/grpcapi"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/adapter/secondary/catalogevents"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/adapter/secondary/inproccache"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/adapter/secondary/postgres"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/adapter/secondary/rediscache"
	catalogcfg "github.com/someguy3021/hypermarket-platform/services/catalog/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

// catalogBus builds the active event-bus engine's publisher and consumer
// behind BROKER_TYPE (kafka | nats; kafka also serves redpanda/nisshi).
// nil, nil = the seam is disabled (no broker configured) — the write path
// keeps working and TTL covers cross-replica invalidation.
func catalogBus(ctx context.Context, cfg catalogcfg.Config, log *slog.Logger) (eventbus.Publisher, eventbus.Consumer) {
	switch cfg.BrokerType {
	case "nats":
		if cfg.NATSURL == "" {
			log.Info("BROKER_TYPE=nats without NATS_URL, catalog events disabled")
			return nil, nil
		}
		natsCfg := nats.Config{URL: cfg.NATSURL, ClientID: cfg.ServiceName}
		pub, err := nats.NewPublisher(ctx, natsCfg)
		if err != nil {
			log.Warn("nats publisher", "error", err)
			return nil, nil
		}
		return pub, nats.NewConsumerGroup(natsCfg, 3)
	default: // kafka (also serves the Kafka-API engines redpanda/nisshi)
		brokers := cfg.KafkaBrokerList()
		if len(brokers) == 0 {
			log.Info("no KAFKA_BROKERS, catalog events disabled")
			return nil, nil
		}
		pub, err := kafka.NewPublisher(ctx, kafka.Config{Brokers: brokers, ClientID: cfg.ServiceName})
		if err != nil {
			log.Warn("kafka publisher", "error", err)
			return nil, nil
		}
		return pub, kafka.NewConsumerGroup(kafka.Config{Brokers: brokers, ClientID: cfg.ServiceName + "-consumer"}, 3)
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		direction := "up"
		if len(os.Args) > 2 {
			direction = os.Args[2]
		}
		if err := runMigrate(direction); err != nil {
			slog.Error("migrate failed", "error", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		slog.Error("catalog exited with error", "error", err)
		os.Exit(1)
	}
}

func runMigrate(direction string) error {
	cfg := catalogcfg.Load()
	log := obs.NewLogger(cfg.LogLevel, cfg.LogFormat)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return postgres.Migrate(ctx, cfg.PGDSN, direction, log)
}

func run() error {
	cfg := catalogcfg.Load()
	log := obs.NewLogger(cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(log)
	log.Info("starting", "service", cfg.ServiceName, "version", cfg.ServiceVersion)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTracer, err := obs.InitTracer(ctx, obs.TracerConfig{
		ServiceName:    cfg.ServiceName,
		ServiceVersion: cfg.ServiceVersion,
		Endpoint:       cfg.OtelEndpoint,
		SampleRatio:    cfg.OtelSampleRatio,
	})
	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTracer(shutdownCtx); err != nil {
			log.Warn("tracer shutdown", "error", err)
		}
	}()

	pool, err := pg.New(ctx, pg.Config{DSN: cfg.PGDSN, MaxConns: cfg.PGMaxConns})
	if err != nil {
		return err
	}
	defer pool.Close()

	// Semantic half of hybrid search: enabled only with an embeddings
	// endpoint (the inference gateway). Without one the service stays
	// lexical-only and the embedding indexer is a no-op.
	var embedder catalog.Embedder
	if cfg.EmbeddingsURL != "" {
		embedder = postgres.NewEmbedderClient(cfg.EmbeddingsURL, cfg.EmbeddingsTimeout)
		log.Info("embeddings enabled", "url", cfg.EmbeddingsURL)
	} else {
		log.Info("embeddings endpoint not configured, search stays lexical-only")
	}

	productRepo := postgres.NewProductRepository(pool, embedder, log)

	// L1 cache over the storefront hot path: CATALOG_CACHE_L1=false turns
	// it into a pass-through for A/B load runs. CATALOG_REDIS_ADDR wraps
	// it with the shared L2 store (Redis/Valkey — the cache role). The
	// layer metrics stay out of the adapters (arch model denies
	// adapter-secondary -> pkg-obs): the composition root wires their
	// hooks to the pkg/obs counters.
	l1cache := inproccache.New(inproccache.Config{
		Enabled: cfg.CacheEnabled,
		TTL:     cfg.CacheTTL,
		Entries: cfg.CacheEntries,
		OnLookup: func(hit bool) { obs.CacheLookup("l1", hit) },
		OnEvict:  func() { obs.CacheEvicted("l1") },
	})
	var productCache catalog.ProductCache = l1cache
	if cfg.CacheRedisAddr != "" {
		redisClient := redis.NewClient(&redis.Options{Addr: cfg.CacheRedisAddr})
		defer func() {
			if err := redisClient.Close(); err != nil {
				log.Warn("redis close", "error", err)
			}
		}()
		productCache = rediscache.New(redisClient, l1cache, cfg.CacheL2TTL, func(hit bool) {
			obs.CacheLookup("l2", hit)
		})
		log.Info("l2 cache enabled", "addr", cfg.CacheRedisAddr, "ttl", cfg.CacheL2TTL)
	}

	// Product-change events (BROKER_TYPE, ADR 2026-12-11): every replica
	// publishes writes and subscribes to the same topic, so all caches —
	// local L1 and shared L2 — flush on any product change. nil, nil, nil
	// = the broker seam is disabled and TTL covers invalidation.
	pub, consumer := catalogBus(ctx, cfg, log)
	var changes catalog.ChangePublisher
	if pub != nil {
		changes = catalogevents.NewPublisher(pub, cfg.EventsTopic, log)
	}

	catalogSvc := catalog.NewService(productRepo, productCache, changes)
	catalogAPI := grpcapi.NewServer(catalogSvc, log)

	if consumer != nil {
		go func() {
			if err := catalogevents.StartConsumer(ctx, consumer, cfg.EventsTopic, "catalog-cache", catalogSvc, log); err != nil {
				log.Warn("catalog events consumer stopped", "error", err)
			}
		}()
	}

	// Backfill loop: embeds products that lack a vector (seeds, imports).
	indexer := catalog.NewEmbeddingIndexer(productRepo, embedder, log,
		cfg.EmbeddingInterval, cfg.EmbeddingBatch)
	go indexer.Run(ctx)

	return server.Run(ctx, server.Spec{
		Service:  cfg.ServiceName,
		Version:  cfg.ServiceVersion,
		Logger:   log,
		HTTPAddr: cfg.HTTPAddr,
		GRPCAddr: cfg.GRPCAddr,
		RegisterGRPC: func(s *grpc.Server) {
			catalogv1.RegisterCatalogServiceServer(s, catalogAPI)
		},
		Readiness:        []server.HealthChecker{pg.Probe{Pool: pool}},
		EnableReflection: cfg.GRPCReflection,
	}, cfg.ShutdownTimeout)
}
