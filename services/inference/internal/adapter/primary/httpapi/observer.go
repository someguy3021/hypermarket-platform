// observer.go implements the gateway.Observer port with Prometheus. It lives
// in the transport adapter: the use case layer stays metrics-framework-free.
package httpapi

import (
	"context"
	"errors"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/someguy3021/hypermarket-platform/services/inference/internal/usecase/gateway"
)

// PromObserver is the Prometheus implementation of gateway.Observer.
type PromObserver struct {
	requests *prometheus.CounterVec
	latency  *prometheus.HistogramVec
	tokens   *prometheus.CounterVec
}

// NewPromObserver builds and registers the collector set with the default
// registry. Tests construct several instances per process — registration is
// tolerant of duplicates.
func NewPromObserver() *PromObserver {
	m := &PromObserver{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "hm_inference_requests_total",
			Help: "Upstream model calls by alias, upstream and HTTP code.",
		}, []string{"alias", "upstream", "code"}),
		latency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "hm_inference_upstream_latency_seconds",
			Help:    "Upstream call latency by alias and upstream.",
			Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60},
		}, []string{"alias", "upstream"}),
		tokens: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "hm_inference_tokens_total",
			Help: "Token usage by alias, upstream and kind (input/output).",
		}, []string{"alias", "upstream", "kind"}),
	}
	for _, c := range []prometheus.Collector{m.requests, m.latency, m.tokens} {
		if err := prometheus.Register(c); err != nil {
			var already prometheus.AlreadyRegisteredError
			if !errors.As(err, &already) {
				panic(err)
			}
		}
	}
	return m
}

// Observe records one finished upstream attempt; usage may be zero-valued
// when the upstream did not report it.
func (m *PromObserver) Observe(_ context.Context, alias, upstream string, code int, latency time.Duration, usage gateway.Usage) {
	m.requests.WithLabelValues(alias, upstream, codeLabel(code)).Inc()
	m.latency.WithLabelValues(alias, upstream).Observe(latency.Seconds())
	if usage.InputTokens > 0 {
		m.tokens.WithLabelValues(alias, upstream, "input").Add(float64(usage.InputTokens))
	}
	if usage.OutputTokens > 0 {
		m.tokens.WithLabelValues(alias, upstream, "output").Add(float64(usage.OutputTokens))
	}
}

// codeLabel buckets HTTP codes so the cardinality stays sane (2xx / 4xx /
// 5xx / error for transport failures).
func codeLabel(code int) string {
	switch {
	case code >= 200 && code < 300:
		return "2xx"
	case code >= 400 && code < 500:
		return "4xx"
	case code >= 500:
		return "5xx"
	default:
		return "error"
	}
}
