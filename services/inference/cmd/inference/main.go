// Command inference is the composition root of the LLM gateway — a separate,
// self-hostable service speaking the OpenAI-compatible protocol on behalf of
// every model consumer in the platform (roadmap stage E2). Upstreams are
// local serving engines (llama.cpp, vLLM) or API providers; the routing
// table arrives via INFERENCE_UPSTREAMS / INFERENCE_ALIASES.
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

	"github.com/someguy3021/hypermarket-platform/services/inference/internal/adapter/primary/httpapi"
	inferencecfg "github.com/someguy3021/hypermarket-platform/services/inference/internal/config"
	"github.com/someguy3021/hypermarket-platform/services/inference/internal/usecase/gateway"
)

func main() {
	if err := run(); err != nil {
		slog.Error("inference exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := inferencecfg.Load()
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

	routing, err := gateway.ParseRouting(cfg.UpstreamsJSON, cfg.AliasesJSON)
	if err != nil {
		return err
	}
	log.Info("routing table loaded", "upstreams", len(routing.Upstreams), "aliases", len(routing.Aliases))

	svc := gateway.NewService(routing, cfg.UpstreamTimeout, log, httpapi.NewPromObserver())
	routes := httpapi.NewServer(svc, log).Routes

	return server.Run(ctx, server.Spec{
		Service:    cfg.ServiceName,
		Version:    cfg.ServiceVersion,
		Logger:     log,
		HTTPAddr:   cfg.HTTPAddr,
		HTTPRoutes: routes,
	}, cfg.ShutdownTimeout)
}
