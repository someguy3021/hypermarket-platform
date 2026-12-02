// Command admin is the composition root of the admin service: a thin
// aggregate of downstream reads/writes (orders, stock, notifications) behind
// hm.admin.v1, gated by the gateway's role=admin routes.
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

	adminv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/admin/v1"
	checkoutv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/checkout/v1"
	inventoryv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/inventory/v1"
	notificationsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/notifications/v1"
	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	pg "github.com/someguy3021/hypermarket-platform/pkg/postgres"
	"github.com/someguy3021/hypermarket-platform/pkg/server"

	"github.com/someguy3021/hypermarket-platform/services/admin/internal/adapter/primary/grpcapi"
	"github.com/someguy3021/hypermarket-platform/services/admin/internal/adapter/secondary/postgres"
	"github.com/someguy3021/hypermarket-platform/services/admin/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/admin/internal/usecase/campaigns"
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
		slog.Error("admin exited with error", "error", err)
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

	dial := func(addr string) (*grpc.ClientConn, error) {
		return grpc.NewClient(addr,
			grpc.WithTransportCredentials(insecure.NewCredentials()), // cluster-internal
			grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		)
	}
	checkoutConn, err := dial(cfg.CheckoutGRPCAddr)
	if err != nil {
		return err
	}
	defer checkoutConn.Close()
	inventoryConn, err := dial(cfg.InventoryGRPCAddr)
	if err != nil {
		return err
	}
	defer inventoryConn.Close()
	notificationsConn, err := dial(cfg.NotificationsGRPCAddr)
	if err != nil {
		return err
	}
	defer notificationsConn.Close()

	pool, err := pg.New(ctx, pg.Config{DSN: cfg.PGDSN, MaxConns: cfg.PGMaxConns})
	if err != nil {
		return err
	}
	defer pool.Close()

	campaignRepo := postgres.NewCampaignRepository(pool)
	campaignsSvc := campaigns.NewService(campaignRepo)

	api := grpcapi.NewServer(grpcapi.Clients{
		Checkout:      checkoutv1.NewCheckoutServiceClient(checkoutConn),
		Inventory:     inventoryv1.NewInventoryServiceClient(inventoryConn),
		Notifications: notificationsv1.NewNotificationsServiceClient(notificationsConn),
	}, campaignsSvc, cfg.UpstreamTimeout, log)

	return server.Run(ctx, server.Spec{
		Service:  cfg.ServiceName,
		Version:  cfg.ServiceVersion,
		Logger:   log,
		HTTPAddr: cfg.HTTPAddr,
		GRPCAddr: cfg.GRPCAddr,
		RegisterGRPC: func(s *grpc.Server) {
			adminv1.RegisterAdminServiceServer(s, api)
		},
		Readiness:        []server.HealthChecker{pg.Probe{Pool: pool}},
		EnableReflection: cfg.GRPCReflection,
	}, cfg.ShutdownTimeout)
}
