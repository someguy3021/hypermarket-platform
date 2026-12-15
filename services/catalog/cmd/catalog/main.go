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

	"google.golang.org/grpc"

	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	pg "github.com/someguy3021/hypermarket-platform/pkg/postgres"
	"github.com/someguy3021/hypermarket-platform/pkg/server"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/adapter/primary/grpcapi"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/adapter/secondary/postgres"
	catalogcfg "github.com/someguy3021/hypermarket-platform/services/catalog/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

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
	catalogSvc := catalog.NewService(productRepo)
	catalogAPI := grpcapi.NewServer(catalogSvc, log)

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
