package gateway

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Metrics is the inference gateway's Prometheus surface: requests, latency
// and token usage per alias/upstream. Registered once per process through
// NewMetrics.
type Metrics struct {
	requests *prometheus.CounterVec
	latency  *prometheus.HistogramVec
	tokens   *prometheus.CounterVec

	once sync.Once
}

// NewMetrics builds and registers the collector set with the default
// registry.
func NewMetrics() *Metrics {
	m := &Metrics{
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
	m.once.Do(func() {
		// Tests construct several Service instances per process; the first
		// registration wins and later ones are no-ops.
		for _, c := range []prometheus.Collector{m.requests, m.latency, m.tokens} {
			if err := prometheus.Register(c); err != nil {
				var already prometheus.AlreadyRegisteredError
				if !errors.As(err, &already) {
					panic(err)
				}
			}
		}
	})
	return m
}

// Observe records one finished upstream attempt; usage may be zero-valued
// when the upstream did not report it.
func (m *Metrics) Observe(_ context.Context, alias, upstream string, code int, latency time.Duration, usage Usage) {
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
