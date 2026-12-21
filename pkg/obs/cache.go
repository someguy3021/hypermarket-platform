package obs

import (
	"sync"

	"github.com/prometheus/client_golang/prometheus"
)

// cacheMetricsCollector counts cache outcomes per layer. One instance per
// process: the default registry must not get duplicate registrations (tests
// boot many service instances).
type cacheMetricsCollector struct {
	requests  *prometheus.CounterVec
	evictions *prometheus.CounterVec
	inflight  prometheus.Gauge
}

var (
	cacheMetricsOnce sync.Once
	cacheMetricsInst *cacheMetricsCollector
)

// cacheMetrics returns the process-wide cache collector.
func cacheMetrics() *cacheMetricsCollector {
	cacheMetricsOnce.Do(func() {
		cacheMetricsInst = &cacheMetricsCollector{
			requests: prometheus.NewCounterVec(prometheus.CounterOpts{
				Namespace: "hm",
				Subsystem: "cache",
				Name:      "requests_total",
				Help:      "Cache lookups by cache layer and outcome (hit/miss).",
			}, []string{"layer", "result"}),
			evictions: prometheus.NewCounterVec(prometheus.CounterOpts{
				Namespace: "hm",
				Subsystem: "cache",
				Name:      "evictions_total",
				Help:      "Entries evicted (expired or capacity) by cache layer.",
			}, []string{"layer"}),
			inflight: prometheus.NewGauge(prometheus.GaugeOpts{
				Namespace: "hm",
				Subsystem: "cache",
				Name:      "inflight",
				Help:      "In-flight origin fetches, post singleflight deduplication.",
			}),
		}
		prometheus.MustRegister(cacheMetricsInst.requests, cacheMetricsInst.evictions, cacheMetricsInst.inflight)
	})
	return cacheMetricsInst
}

// CacheLookup records one cache read outcome. layer is "l1" (in-process) or
// "l2" (shared RESP store).
func CacheLookup(layer string, hit bool) {
	result := "miss"
	if hit {
		result = "hit"
	}
	cacheMetrics().requests.WithLabelValues(layer, result).Inc()
}

// CacheEvicted counts one eviction (expiry or capacity) for the layer.
func CacheEvicted(layer string) {
	cacheMetrics().evictions.WithLabelValues(layer).Inc()
}

// CacheFetch marks one origin fetch in flight; the returned func completes
// it. Deferred by the caller around singleflight-do blocks.
func CacheFetch() func() {
	g := cacheMetrics().inflight
	g.Inc()
	return g.Dec
}
