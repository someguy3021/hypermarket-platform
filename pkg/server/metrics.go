package server

import (
	"context"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// grpcMetricsCollector measures unary RPC duration/outcome per method and
// code. One instance per process: the default registry must not get
// duplicate registrations across server.Run calls (tests boot many servers).
type grpcMetricsCollector struct {
	duration *prometheus.HistogramVec
}

var (
	metricsOnce sync.Once
	metricsInst *grpcMetricsCollector
)

// grpcMetrics returns the process-wide collector.
func grpcMetrics() *grpcMetricsCollector {
	metricsOnce.Do(func() {
		metricsInst = &grpcMetricsCollector{
			duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
				Namespace: "hm",
				Subsystem: "grpc",
				Name:      "request_duration_seconds",
				Help:      "Unary RPC duration by method and status code.",
				Buckets:   []float64{0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
			}, []string{"method", "code"}),
		}
		prometheus.MustRegister(metricsInst)
	})
	return metricsInst
}

func (c *grpcMetricsCollector) Collect(ch chan<- prometheus.Metric) {
	c.duration.Collect(ch)
}

func (c *grpcMetricsCollector) Describe(descs chan<- *prometheus.Desc) {
	c.duration.Describe(descs)
}

// statsHandler returns a grpc.StatsHandler that times RPC handling. Wrapped
// over otelgrpc by ChainUnaryInterceptor-friendly composition in Run.
func (c *grpcMetricsCollector) unaryTimer() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		c.duration.WithLabelValues(info.FullMethod, status.Code(err).String()).Observe(time.Since(start).Seconds())
		return resp, err
	}
}

// codeOf is a tiny helper for future metric users.
func codeOf(err error) codes.Code { return status.Code(err) }
