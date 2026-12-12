// Command analytics is the composition root of the analytics service:
// consumes order events from the event bus (broker engine picked by
// BROKER_TYPE: Kafka-API engines or NATS JetStream) into daily aggregates
// and serves lifetime stats.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"

	analyticsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/analytics/v1"
	"github.com/someguy3021/hypermarket-platform/pkg/eventbus"
	"github.com/someguy3021/hypermarket-platform/pkg/kafka"
	"github.com/someguy3021/hypermarket-platform/pkg/nats"
	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	pg "github.com/someguy3021/hypermarket-platform/pkg/postgres"
	"github.com/someguy3021/hypermarket-platform/pkg/server"

	"github.com/someguy3021/hypermarket-platform/services/analytics/internal/adapter/primary/grpcapi"
	"github.com/someguy3021/hypermarket-platform/services/analytics/internal/adapter/secondary/kafkaconsumer"
	"github.com/someguy3021/hypermarket-platform/services/analytics/internal/adapter/secondary/postgres"
	"github.com/someguy3021/hypermarket-platform/services/analytics/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/analytics/internal/usecase/analytics"
)

// eventBusConsumer builds the active engine's consumer behind the
// engine-neutral contract; nil means "broker not configured" (the consumer
// stays off, the service still serves its stats).
func eventBusConsumer(cfg config.Config) (eventbus.Consumer, error) {
	switch cfg.BrokerType {
	case "nats":
		if cfg.NATSURL == "" {
			return nil, nil
		}
		return nats.NewConsumerGroup(nats.Config{URL: cfg.NATSURL, ClientID: cfg.ServiceName + "-consumer"}, 3), nil
	default: // kafka (also serves the Kafka-API engines redpanda/nisshi)
		brokers := cfg.KafkaBrokerList()
		if len(brokers) == 0 {
			return nil, nil
		}
		return kafka.NewConsumerGroup(kafka.Config{Brokers: brokers, ClientID: cfg.ServiceName + "-consumer"}, 3), nil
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
		slog.Error("analytics exited with error", "error", err)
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
		"topic", cfg.OrdersTopic, "group", cfg.ConsumerGroup)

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

	consumerGroup, err := eventBusConsumer(cfg)
	if err != nil {
		return err
	}

	repo := postgres.NewRepository(pool)
	svc := analytics.NewService(repo)
	consumer := kafkaconsumer.New(svc, log)
	if consumerGroup != nil {
		if err := consumer.Consume(ctx, consumerGroup, cfg.ConsumerGroup, cfg.OrdersTopic); err != nil {
			return err
		}
	} else {
		log.Info("broker not configured, order-events consumer disabled")
	}

	api := grpcapi.NewServer(svc, log)
	return server.Run(ctx, server.Spec{
		Service:  cfg.ServiceName,
		Version:  cfg.ServiceVersion,
		Logger:   log,
		HTTPAddr: cfg.HTTPAddr,
		GRPCAddr: cfg.GRPCAddr,
		RegisterGRPC: func(s *grpc.Server) {
			analyticsv1.RegisterAnalyticsServiceServer(s, api)
		},
		Readiness:        []server.HealthChecker{pg.Probe{Pool: pool}},
		EnableReflection: cfg.GRPCReflection,
	}, cfg.ShutdownTimeout)
}
