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
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/admingrpc"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/assistantgrpc"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/authgrpc"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/authjwt"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/cartgrpc"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/cataloggrpc"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/reviewsgrpc"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/checkoutgrpc"
	gatewaycfg "github.com/someguy3021/hypermarket-platform/services/gateway/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewadmin"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewassistant"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewauth"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcart"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewreviews"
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

	// Chat consultant (optional: nil assistant disables the chat routes).
	assistantClient, err := assistantgrpc.New(cfg.AssistantAddr, cfg.UpstreamTimeout)
	if err != nil {
		return err
	}
	defer assistantClient.Close()
	assistantSvc := viewassistant.NewService(assistantClient, log)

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

	reviewsConn, err := grpc.NewClient(cfg.ReviewsAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), // cluster-internal
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return err
	}
	defer reviewsConn.Close()
	reviewsSvc := viewreviews.NewService(reviewsgrpc.New(reviewsConn, cfg.UpstreamTimeout))

	// Identity + admin surface: enabled only with the shared JWT secret.
	var authSvc *viewauth.Service
	var adminClient *viewadmin.Service
	if cfg.JWTSecret != "" {
		authConn, err := grpc.NewClient(cfg.AuthAddr,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		)
		if err != nil {
			return err
		}
		defer authConn.Close()
		authSvc = viewauth.NewService(authjwt.New(cfg.JWTSecret), authgrpc.New(authConn, cfg.UpstreamTimeout))

		adminConn, err := grpc.NewClient(cfg.AdminAddr,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		)
		if err != nil {
			return err
		}
		defer adminConn.Close()
		adminClient = viewadmin.NewService(admingrpc.New(adminConn, cfg.UpstreamTimeout))
	} else {
		log.Info("JWT secret not configured: identity and admin routes disabled")
	}

	routes := httpapi.NewRouter(httpapi.Config{
		RequestTimeout: cfg.RequestTimeout,
		MaxConcurrent:  cfg.MaxConcurrent,
		CORSOrigins:    cfg.CORSOrigins,
	}, viewSvc, checkoutSvc, cartSvc, authSvc, adminClient, assistantSvc, reviewsSvc,
		httpapi.AssistantConfig{TurnTimeout: cfg.AssistantTurnTimeout}, log)

	// No Readiness probes on purpose: the gateway is designed to serve
	// degraded responses when downstream services are down.
	// HTTPRoutesTimeout is disabled (-1): routes manage their own ceilings,
	// and the assistant chat route is a long-lived SSE stream.
	return server.Run(ctx, server.Spec{
		Service:           cfg.ServiceName,
		Version:           cfg.ServiceVersion,
		Logger:            log,
		HTTPAddr:          cfg.HTTPAddr,
		HTTPRoutes:        routes,
		HTTPRoutesTimeout: -1,
	}, cfg.ShutdownTimeout)
}
