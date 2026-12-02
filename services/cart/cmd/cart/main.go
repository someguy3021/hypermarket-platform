// Command cart is the composition root of the cart service: anonymous
// session carts on Redis, sku+quantity only (checkout snapshots prices).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"

	cartv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/cart/v1"
	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/pkg/server"

	"github.com/someguy3021/hypermarket-platform/services/cart/internal/adapter/primary/grpcapi"
	"github.com/someguy3021/hypermarket-platform/services/cart/internal/adapter/secondary/rediscart"
	"github.com/someguy3021/hypermarket-platform/services/cart/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/cart/internal/usecase/cartbasket"
)

func main() {
	if err := run(); err != nil {
		slog.Error("cart exited with error", "error", err)
		os.Exit(1)
	}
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

	client := redisClient(cfg.RedisAddr)
	defer client.Close()

	repo := rediscart.New(client, cfg.CartTTL)
	svc := cartbasket.NewService(repo)
	api := grpcapi.NewServer(svc, log)

	return server.Run(ctx, server.Spec{
		Service:  cfg.ServiceName,
		Version:  cfg.ServiceVersion,
		Logger:   log,
		HTTPAddr: cfg.HTTPAddr,
		GRPCAddr: cfg.GRPCAddr,
		RegisterGRPC: func(s *grpc.Server) {
			cartv1.RegisterCartServiceServer(s, api)
		},
		EnableReflection: cfg.GRPCReflection,
	}, cfg.ShutdownTimeout)
}
