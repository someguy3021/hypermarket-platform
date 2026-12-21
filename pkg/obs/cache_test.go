package obs

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

// counterSum sums a named counter family from the default registry (the
// cache collector registers there via sync.Once).
func counterSum(t *testing.T, name string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	for _, f := range families {
		if f.GetName() != name {
			continue
		}
		var sum float64
		for _, m := range f.GetMetric() {
			if m.GetCounter() != nil {
				sum += m.GetCounter().GetValue()
			}
		}
		return sum
	}
	return 0
}

func gaugeValue(t *testing.T, name string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	for _, f := range families {
		if f.GetName() != name {
			continue
		}
		for _, m := range f.GetMetric() {
			if m.GetGauge() != nil {
				return m.GetGauge().GetValue()
			}
		}
	}
	return 0
}

// TestCacheLookupCounters: hits and misses land in distinct result labels
// of hm_cache_requests_total.
func TestCacheLookupCounters(t *testing.T) {
	before := counterSum(t, "hm_cache_requests_total")
	CacheLookup("l1", true)
	CacheLookup("l1", false)
	CacheLookup("l2", true)
	after := counterSum(t, "hm_cache_requests_total")
	if after-before != 3 {
		t.Fatalf("requests counter delta: got %v, want 3", after-before)
	}
}

// TestCacheEvictedCounter increments the per-layer eviction counter.
func TestCacheEvictedCounter(t *testing.T) {
	before := counterSum(t, "hm_cache_evictions_total")
	CacheEvicted("l1")
	CacheEvicted("l1")
	after := counterSum(t, "hm_cache_evictions_total")
	if after-before != 2 {
		t.Fatalf("evictions counter delta: got %v, want 2", after-before)
	}
}

// TestCacheFetchPairsIncDec: the in-flight gauge goes up while the fetch
// runs and comes back to baseline when the returned func completes.
func TestCacheFetchPairsIncDec(t *testing.T) {
	done := CacheFetch()
	if v := gaugeValue(t, "hm_cache_inflight"); v != 1 {
		t.Fatalf("inflight during fetch: got %v, want 1", v)
	}
	done()
	if v := gaugeValue(t, "hm_cache_inflight"); v != 0 {
		t.Fatalf("inflight after fetch: got %v, want 0", v)
	}
}
