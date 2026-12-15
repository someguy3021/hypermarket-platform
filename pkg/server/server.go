// Package server is the uniform runtime every Hypermarket service is hosted
// in: one HTTP server for probes and metrics (plus optional routes), one
// gRPC server with unified interceptors, readiness gating and graceful
// shutdown on SIGINT/SIGTERM. The service template wires its handlers into
// this runner and gets production behaviour for free.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

// HealthChecker is a dependency probe for readiness (e.g. a database pool).
// Satisfied structurally by adapters; no adapter needs to import this package.
type HealthChecker interface {
	Name() string
	Check(ctx context.Context) error
}

// CheckFunc adapts a function into a HealthChecker.
type CheckFunc struct {
	ProbeName string
	Fn        func(ctx context.Context) error
}

func (c CheckFunc) Name() string                    { return c.ProbeName }
func (c CheckFunc) Check(ctx context.Context) error { return c.Fn(ctx) }

// Spec describes one service instance for Run.
type Spec struct {
	Service  string // service name for logs/metrics
	Version  string
	Logger   *slog.Logger
	HTTPAddr string // probes + metrics + optional routes; required
	GRPCAddr string // optional: empty means the service has no gRPC API
	// RegisterGRPC registers service APIs on the gRPC server.
	RegisterGRPC func(s *grpc.Server)
	// HTTPRoutes installs service-specific HTTP handlers on the router.
	HTTPRoutes func(r chi.Router)
	// HTTPRoutesTimeout wraps the HTTPRoutes group in a blanket request
	// timeout; zero means the historical default of 10s. A negative value
	// disables the blanket (routes manage their own ceilings) — required for
	// long-lived responses such as the assistant's SSE stream; non-streaming
	// routes then apply their own middleware.Timeout.
	HTTPRoutesTimeout time.Duration
	// Readiness probes gate /readyz; liveness never consults them.
	Readiness []HealthChecker
	// EnableReflection turns on gRPC server reflection (dev convenience).
	EnableReflection bool
}

// Run serves the service until ctx is cancelled (normally by SIGINT/SIGTERM),
// then drains both servers within the given timeout. It returns nil on a
// clean shutdown and the first hard error otherwise.
func Run(ctx context.Context, spec Spec, shutdownTimeout time.Duration) error {
	log := spec.Logger
	if log == nil {
		log = slog.Default()
	}
	if spec.HTTPAddr == "" {
		return fmt.Errorf("server: HTTPAddr is required")
	}
	// gRPC is optional: edge services (gateway/BFF) serve HTTP only, while
	// domain services host their hm.* contract on GRPCAddr.

	// --- HTTP: probes, metrics, optional routes -------------------------
	api := chi.NewRouter()
	api.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)
	api.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeProbe(w, http.StatusOK, "ok")
	})
	api.Get("/readyz", readinessHandler(spec.Readiness))
	api.Handle("/metrics", promhttp.Handler())
	if spec.HTTPRoutes != nil {
		api.Group(func(r chi.Router) {
			timeout := spec.HTTPRoutesTimeout
			if timeout >= 0 {
				if timeout == 0 {
					timeout = 10 * time.Second
				}
				r.Use(middleware.Timeout(timeout))
			}
			spec.HTTPRoutes(r)
		})
	}

	httpSrv := &http.Server{
		Addr:              spec.HTTPAddr,
		Handler:           otelhttp.NewHandler(api, "http"),
		ReadHeaderTimeout: 5 * time.Second,
	}

	// --- gRPC: health, reflection, unified interceptors ------------------
	var grpcSrv *grpc.Server
	var grpcHealth *health.Server
	if spec.GRPCAddr != "" {
		grpcSrv = grpc.NewServer(
			grpc.StatsHandler(otelgrpc.NewServerHandler()),
			grpc.ChainUnaryInterceptor(recoveryUnary(log), accessLogUnary(log), grpcMetrics().unaryTimer()),
			grpc.ChainStreamInterceptor(recoveryStream(log), accessLogStream(log)),
		)
		grpcHealth = health.NewServer()
		grpcHealth.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
		healthpb.RegisterHealthServer(grpcSrv, grpcHealth)
		if spec.RegisterGRPC != nil {
			spec.RegisterGRPC(grpcSrv)
		}
		if spec.EnableReflection {
			reflection.Register(grpcSrv)
		}
	}

	// --- serve + graceful drain ------------------------------------------
	ln, err := net.Listen("tcp", spec.HTTPAddr)
	if err != nil {
		return fmt.Errorf("server: http listen: %w", err)
	}
	httpErr := make(chan error, 1)
	go func() {
		log.Info("http server starting", "addr", spec.HTTPAddr)
		httpErr <- httpSrv.Serve(ln)
	}()

	var grpcErr chan error
	if grpcSrv != nil {
		grpcErr = make(chan error, 1)
		go func() {
			log.Info("grpc server starting", "addr", spec.GRPCAddr)
			grpcErr <- serveGRPC(grpcSrv, spec.GRPCAddr)
		}()
	}

	<-ctx.Done()
	log.Info("shutdown signal received, draining")

	drainCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if grpcHealth != nil {
		grpcHealth.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
	}
	shutdownErr := httpSrv.Shutdown(drainCtx)
	if grpcSrv != nil {
		stopped := make(chan struct{})
		go func() { grpcSrv.GracefulStop(); close(stopped) }()
		select {
		case <-stopped:
		case <-drainCtx.Done():
			log.Warn("graceful grpc stop timed out, forcing stop")
			grpcSrv.Stop()
		}
	}

	select {
	case e := <-httpErr:
		if e != nil && !errors.Is(e, http.ErrServerClosed) && shutdownErr == nil {
			shutdownErr = e
		}
	default:
	}
	log.Info("shutdown complete")

	switch {
	case shutdownErr != nil:
		return shutdownErr
	default:
		return nil
	}
}

func serveGRPC(s *grpc.Server, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return s.Serve(ln)
}

func readinessHandler(checks []HealthChecker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		for _, c := range checks {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			err := c.Check(ctx)
			cancel()
			if err != nil {
				writeProbe(w, http.StatusServiceUnavailable,
					fmt.Sprintf("check %q failed: %v", c.Name(), err))
				return
			}
		}
		writeProbe(w, http.StatusOK, "ready")
	}
}

func writeProbe(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(msg + "\n"))
}

// errCode extracts a gRPC code from an error for access logs.
func errCode(err error) codes.Code {
	return status.Code(err)
}
