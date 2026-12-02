// Command notifications is the composition root of the notifications
// service: consumes order events from Kafka into a human-readable feed with
// dedupe, retries and a DLQ, and serves the feed over hm.notifications.v1.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"

	notificationsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/notifications/v1"
	"github.com/someguy3021/hypermarket-platform/pkg/kafka"
	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	pg "github.com/someguy3021/hypermarket-platform/pkg/postgres"
	"github.com/someguy3021/hypermarket-platform/pkg/server"

	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/adapter/primary/grpcapi"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/adapter/secondary/kafkaconsumer"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/adapter/secondary/postgres"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/usecase/feed"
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
		slog.Error("notifications exited with error", "error", err)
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

	brokers := cfg.KafkaBrokerList()
	publisher, err := kafka.NewPublisher(ctx, kafka.Config{Brokers: brokers, ClientID: cfg.ServiceName})
	if err != nil {
		return err
	}
	defer publisher.Close()

	feedRepo := postgres.NewFeedRepository(pool)
	feedSvc := feed.NewService(feedRepo)
	consumer := kafkaconsumer.New(feedSvc, publisher, cfg.OrdersDLQ, log)
	if err := consumer.Start(ctx, kafka.Config{Brokers: brokers, ClientID: cfg.ServiceName + "-consumer"},
		cfg.ConsumerGroup, cfg.OrdersTopic); err != nil {
		return err
	}

	api := grpcapi.NewServer(feedSvc, log)
	return server.Run(ctx, server.Spec{
		Service:  cfg.ServiceName,
		Version:  cfg.ServiceVersion,
		Logger:   log,
		HTTPAddr: cfg.HTTPAddr,
		GRPCAddr: cfg.GRPCAddr,
		RegisterGRPC: func(s *grpc.Server) {
			notificationsv1.RegisterNotificationsServiceServer(s, api)
		},
		Readiness:        []server.HealthChecker{pg.Probe{Pool: pool}},
		EnableReflection: cfg.GRPCReflection,
	}, cfg.ShutdownTimeout)
}
