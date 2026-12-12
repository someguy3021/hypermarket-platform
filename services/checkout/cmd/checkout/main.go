// Command checkout is the composition root of the checkout service: the
// create-order saga (price snapshots -> inventory reservation -> mock
// payment) with idempotent entry and compensation on decline.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"

	checkoutv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/checkout/v1"
	"github.com/someguy3021/hypermarket-platform/pkg/eventbus"
	"github.com/someguy3021/hypermarket-platform/pkg/kafka"
	"github.com/someguy3021/hypermarket-platform/pkg/nats"
	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	pg "github.com/someguy3021/hypermarket-platform/pkg/postgres"
	"github.com/someguy3021/hypermarket-platform/pkg/server"

	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/adapter/primary/grpcapi"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/adapter/secondary/admingrpc"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/adapter/secondary/cataloggrpc"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/adapter/secondary/inventorygrpc"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/adapter/secondary/outboxrelay"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/adapter/secondary/paymentsgrpc"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/adapter/secondary/postgres"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/checkout/internal/usecase/checkout"
)

// eventBusPublisher builds the active engine's publisher behind the
// engine-neutral contract; nil, nil means "broker not configured" (the
// relay stays off and events wait in the outbox table).
func eventBusPublisher(ctx context.Context, cfg config.Config, log *slog.Logger) (eventbus.Publisher, error) {
	switch cfg.BrokerType {
	case "nats":
		if cfg.NATSURL == "" {
			log.Info("BROKER_TYPE=nats without NATS_URL, outbox relay disabled")
			return nil, nil
		}
		return nats.NewPublisher(ctx, nats.Config{URL: cfg.NATSURL, ClientID: cfg.ServiceName})
	default: // kafka (also serves the Kafka-API engines redpanda/nisshi)
		brokers := cfg.KafkaBrokerList()
		if len(brokers) == 0 {
			return nil, nil
		}
		return kafka.NewPublisher(ctx, kafka.Config{Brokers: brokers, ClientID: cfg.ServiceName})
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
		slog.Error("checkout exited with error", "error", err)
		os.Exit(1)
	}
}

func runMigrate(direction string) error {
	cfg := config.Load()
	log := obs.NewLogger(cfg.LogLevel, cfg.LogFormat)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return postgres.Migrate(ctx, cfg.PGDSN, direction, log)
}

func run() error {
	cfg := config.Load()
	log := obs.NewLogger(cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(log)
	log.Info("starting", "service", cfg.ServiceName, "version", cfg.ServiceVersion,
		"payments_addr", cfg.PaymentsGRPCAddr)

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

	dial := func(addr string) (*grpc.ClientConn, error) {
		return grpc.NewClient(addr,
			grpc.WithTransportCredentials(insecure.NewCredentials()), // cluster-internal
			grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		)
	}
	catalogConn, err := dial(cfg.CatalogGRPCAddr)
	if err != nil {
		return err
	}
	defer catalogConn.Close()
	inventoryConn, err := dial(cfg.InventoryGRPCAddr)
	if err != nil {
		return err
	}
	defer inventoryConn.Close()

	orderRepo := postgres.NewOrderRepository(pool)
	outboxRepo := postgres.NewOutboxRepository(pool)

	paymentsConn, err := dial(cfg.PaymentsGRPCAddr)
	if err != nil {
		return err
	}
	defer paymentsConn.Close()
	adminConn, adminPromotions, err := admingrpc.New(cfg.AdminGRPCAddr, cfg.UpstreamTimeout)
	if err != nil {
		return err
	}
	defer adminConn.Close()

	svc := checkout.NewService(
		cataloggrpc.New(catalogConn, cfg.UpstreamTimeout),
		inventorygrpc.New(inventoryConn, cfg.UpstreamTimeout),
		paymentsgrpc.New(paymentsConn, cfg.UpstreamTimeout),
		orderRepo,
		outboxRepo,
		adminPromotions,
		log,
	)

	// Outbox relay: publishes order events through the broker role's active
	// engine (BROKER_TYPE, ADR 2026-12-11). Kafka-API engines (kafka,
	// redpanda, nisshi) all speak the Kafka protocol; NATS is the nano
	// profile. Unconfigured broker -> events accumulate in the outbox table.
	publisher, err := eventBusPublisher(ctx, cfg, log)
	if err != nil {
		return err
	}
	if publisher != nil {
		defer publisher.Close()
		relay := outboxrelay.New(outboxRepo, publisher, cfg.OrdersTopic, cfg.RelayInterval, cfg.RelayBatch, log)
		go relay.Run(ctx)
	} else {
		log.Info("broker not configured, outbox relay disabled")
	}

	api := grpcapi.NewServer(svc, log)

	return server.Run(ctx, server.Spec{
		Service:  cfg.ServiceName,
		Version:  cfg.ServiceVersion,
		Logger:   log,
		HTTPAddr: cfg.HTTPAddr,
		GRPCAddr: cfg.GRPCAddr,
		RegisterGRPC: func(s *grpc.Server) {
			checkoutv1.RegisterCheckoutServiceServer(s, api)
		},
		Readiness:        []server.HealthChecker{pg.Probe{Pool: pool}},
		EnableReflection: cfg.GRPCReflection,
	}, cfg.ShutdownTimeout)
}
