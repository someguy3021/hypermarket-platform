// Command media is the composition root of the media service: multipart
// image uploads, resize to a 512px thumb, content-addressed local storage.
// HTTP-native (no gRPC contract).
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

	"github.com/someguy3021/hypermarket-platform/services/media/internal/adapter/primary/httpapi"
	"github.com/someguy3021/hypermarket-platform/services/media/internal/adapter/secondary/localstore"
	"github.com/someguy3021/hypermarket-platform/services/media/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/media/internal/usecase/media"
)

func main() {
	if err := run(); err != nil {
		slog.Error("media exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()
	log := obs.NewLogger(cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(log)
	log.Info("starting", "service", cfg.ServiceName, "version", cfg.ServiceVersion,
		"dir", cfg.StorageDir)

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

	store, err := localstore.New(cfg.StorageDir)
	if err != nil {
		return err
	}
	svc := media.NewService(store)
	routes := httpapi.NewRouter(svc, log)

	return server.Run(ctx, server.Spec{
		Service:    cfg.ServiceName,
		Version:    cfg.ServiceVersion,
		Logger:     log,
		HTTPAddr:   cfg.HTTPAddr,
		HTTPRoutes: routes,
	}, cfg.ShutdownTimeout)
}
