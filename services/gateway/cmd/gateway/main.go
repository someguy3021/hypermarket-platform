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

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/pkg/server"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/primary/httpapi"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/cartgrpc"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/cataloggrpc"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/checkoutgrpc"
	gatewaycfg "github.com/someguy3021/hypermarket-platform/services/gateway/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcart"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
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

	checkoutConn, err := grpc.NewClient(cfg.CheckoutAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), // cluster-internal
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return err
	}
	defer checkoutConn.Close()

	viewSvc := viewcatalog.NewService(catalogClient, log)
	checkoutSvc := viewcheckout.NewService(checkoutgrpc.New(checkoutConn, cfg.CheckoutTimeout))

	cartConn, err := grpc.NewClient(cfg.CartAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), // cluster-internal
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return err
	}
	defer cartConn.Close()
	cartSvc := viewcart.NewService(cartgrpc.New(cartConn, cfg.UpstreamTimeout))

	routes := httpapi.NewRouter(httpapi.Config{
		RequestTimeout: cfg.RequestTimeout,
		MaxConcurrent:  cfg.MaxConcurrent,
		CORSOrigins:    cfg.CORSOrigins,
	}, viewSvc, checkoutSvc, cartSvc, log)

	// No Readiness probes on purpose: the gateway is designed to serve
	// degraded responses when downstream services are down.
	return server.Run(ctx, server.Spec{
		Service:    cfg.ServiceName,
		Version:    cfg.ServiceVersion,
		Logger:     log,
		HTTPAddr:   cfg.HTTPAddr,
		HTTPRoutes: routes,
	}, cfg.ShutdownTimeout)
}
