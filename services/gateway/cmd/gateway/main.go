// Command gateway is the composition root of the storefront BFF. The gateway
// is the only service with a hand-written public REST API; downstream it
// speaks gRPC (hm.* contracts). It degrades instead of failing when a
// downstream service is unavailable.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/pkg/server"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/primary/httpapi"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/cataloggrpc"
	gatewaycfg "github.com/someguy3021/hypermarket-platform/services/gateway/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
)

func main() {
	if err := run(); err != nil {
		slog.Error("gateway exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := gatewaycfg.Load()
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

	catalogClient, err := cataloggrpc.New(cfg.CatalogAddr, cfg.UpstreamTimeout)
	if err != nil {
		return err
	}
	defer catalogClient.Close()

	viewSvc := viewcatalog.NewService(catalogClient, log)
	routes := httpapi.NewRouter(httpapi.Config{
		RequestTimeout: cfg.RequestTimeout,
		MaxConcurrent:  cfg.MaxConcurrent,
	}, viewSvc, log)

	// No Readiness probes on purpose: the gateway is designed to serve
	// degraded responses when downstream services are down.
	return server.Run(ctx, server.Spec{
		Service:   cfg.ServiceName,
		Version:   cfg.ServiceVersion,
		Logger:    log,
		HTTPAddr:  cfg.HTTPAddr,
		HTTPRoutes: routes,
	}, cfg.ShutdownTimeout)
}
