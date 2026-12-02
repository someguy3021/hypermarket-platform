// Command payments is the composition root of the payments service: an
// idempotent charge orchestration over a simulated gateway, an HMAC-verified
// webhook endpoint, and refunds for compensation flows.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"

	paymentsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/payments/v1"
	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	pg "github.com/someguy3021/hypermarket-platform/pkg/postgres"
	"github.com/someguy3021/hypermarket-platform/pkg/server"

	"github.com/someguy3021/hypermarket-platform/services/payments/internal/adapter/primary/grpcapi"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/adapter/primary/webhooks"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/adapter/secondary/gatewayfake"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/adapter/secondary/postgres"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/usecase/charge"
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
		slog.Error("payments exited with error", "error", err)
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
		"decline_rate", cfg.PaymentDeclineRate, "flake_rate", cfg.PaymentFlakeRate)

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

	paymentRepo := postgres.NewPaymentRepository(pool)
	webhookRepo := postgres.NewWebhookRepository(pool)
	gateway := gatewayfake.New(cfg.PaymentDeclineRate, cfg.PaymentFlakeRate, nil)
	svc := charge.NewService(gateway, paymentRepo, webhookRepo)
	api := grpcapi.NewServer(svc, log)

	return server.Run(ctx, server.Spec{
		Service:  cfg.ServiceName,
		Version:  cfg.ServiceVersion,
		Logger:   log,
		HTTPAddr: cfg.HTTPAddr,
		GRPCAddr: cfg.GRPCAddr,
		RegisterGRPC: func(s *grpc.Server) {
			paymentsv1.RegisterPaymentsServiceServer(s, api)
		},
		HTTPRoutes:       webhooks.NewRouter(cfg.WebhookSecret, svc, log),
		Readiness:        []server.HealthChecker{pg.Probe{Pool: pool}},
		EnableReflection: cfg.GRPCReflection,
	}, cfg.ShutdownTimeout)
}
