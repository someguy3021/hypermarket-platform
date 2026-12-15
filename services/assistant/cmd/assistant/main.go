// Command assistant is the composition root of the storefront's chat
// consultant (roadmap stage E3): the Eino-backed LLM adapter points at the
// inference gateway, catalog/inventory adapters serve the tools, and the
// hm.assistant.v1 surface streams turns to the gateway's SSE endpoint.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"

	assistantv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/assistant/v1"
	"github.com/someguy3021/hypermarket-platform/pkg/obs"
	"github.com/someguy3021/hypermarket-platform/pkg/server"

	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/adapter/primary/grpcapi"
	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/adapter/secondary/cartgrpc"
	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/adapter/secondary/cataloggrpc"
	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/adapter/secondary/inventorygrpc"
	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/adapter/secondary/llmapi"
	assistantcfg "github.com/someguy3021/hypermarket-platform/services/assistant/internal/config"
	usecase "github.com/someguy3021/hypermarket-platform/services/assistant/internal/usecase/assistant"
)

func main() {
	if err := run(); err != nil {
		slog.Error("assistant exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := assistantcfg.Load()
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

	inventoryClient, err := inventorygrpc.New(cfg.InventoryAddr, cfg.UpstreamTimeout)
	if err != nil {
		return err
	}
	defer inventoryClient.Close()

	// The cart tool writes into the session cart (chat session id == cart
	// session id on the storefront); disabled when the flag is off.
	var cartPort usecase.CartPort
	if cfg.EnableCartTool {
		cartClient, err := cartgrpc.New(cfg.CartAddr, cfg.UpstreamTimeout)
		if err != nil {
			return err
		}
		defer cartClient.Close()
		cartPort = cartClient
	}

	// The LLM tier is optional: an empty ASSISTANT_INFERENCE_URL keeps the
	// assistant on the T0 path only (search answers, no model).
	var llm usecase.LLMClient
	var reranker usecase.Reranker
	if cfg.InferenceURL != "" {
		llm, err = llmapi.New(ctx, cfg.InferenceURL, "hm.t1", cfg.LLMTimeout)
		if err != nil {
			return err
		}
		log.Info("llm tier enabled", "inference", cfg.InferenceURL, "aliases", "hm.t1/hm.t2/hm.judge")
		if cfg.EnableRerank {
			reranker = llmapi.NewRerankClient(cfg.InferenceURL, cfg.LLMTimeout)
			log.Info("rerank stage enabled", "alias", "hm.rerank")
		}
	} else {
		log.Info("inference URL not configured: assistant stays on the T0 path")
	}

	sessions := usecase.NewMemorySessions(cfg.SessionTTL, cfg.SessionMaxMessages)
	svc := usecase.NewService(usecase.Deps{
		Catalog:   catalogClient,
		Inventory: inventoryClient,
		Cart:      cartPort,
		LLM:       llm,
		Sessions:  sessions,
		Reranker:  reranker,
	}, usecase.Options{
		ModelAlias:        "hm.t1",
		EnableCartTool:    cfg.EnableCartTool,
		EnableRerank:      cfg.EnableRerank,
		EnableInlineJudge: cfg.EnableInlineJudge,
		MaxAgentRounds:    cfg.MaxAgentRounds,
	})
	assistantAPI := grpcapi.NewServer(svc, cfg.TurnTimeout, log)

	return server.Run(ctx, server.Spec{
		Service:  cfg.ServiceName,
		Version:  cfg.ServiceVersion,
		Logger:   log,
		HTTPAddr: cfg.HTTPAddr,
		GRPCAddr: cfg.GRPCAddr,
		RegisterGRPC: func(s *grpc.Server) {
			assistantv1.RegisterAssistantServiceServer(s, assistantAPI)
		},
		EnableReflection: cfg.GRPCReflection,
	}, cfg.ShutdownTimeout)
}
