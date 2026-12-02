# Load testing

Scenarios are open-model (`ramping-arrival-rate`): we set requests per
second, not virtual users. Closed-loop profiles hide degradation — when
latency grows, the RPS quietly drops — and coordinated omission flatters
the tails. Arrival-rate profiles keep the pressure constant so p99 moves
tell the truth.

The generator runs on the host, not inside the cluster: otherwise the
generator and the system under test fight for the same CPU.

## Scenarios

| File | Profile | Purpose |
|---|---|---|
| `checkout.js` | ramp 50→200→hold→400 | full funnel; plateau = p99 measurement, step = the knee |
| `catalog-hit.js` | ramp to 1000 rps reads | cache-stampede experiment on hot SKUs |
| `spike.js` | x5 for 30 s | resilience + chaos demo (kill a pod mid-spike) |
| `soak.js` | ~1–2 h moderate | leaks, cache degradation (run before release cuts) |

Zipf-like traffic: ~20% of requests land on 1–2 hot SKUs (with tiny stock
levels, deliberately — the oversell race demo). Think time 0.5–2 s.

## Running

```bash
# via docker — no host k6 install needed (Windows: make load SCENARIO=checkout.js)
docker run --rm --add-host=host.docker.internal:host-gateway -e BASE_URL=http://localhost:8090   -v "$(pwd)/load":/scenarios grafana/k6:0.54.0 run /scenarios/checkout.js

# or a host-installed k6
k6 run -e BASE_URL=http://localhost:8090 load/checkout.js

# results into Prometheus (k6 output) + dashboards: see stage-5 infra
K6_PROMETHEUS_RW_SERVER_URL=http://localhost:9090 \
  k6 run --out experimental-prometheus-rw load/checkout.js
```

## Method (what goes into the README numbers)

- machine specs + versions (host, WSL/docker or k3d, image digests)
- profile: which scenario, stages, duration
- client-side: RPS, p50/p95/p99 from k6 (never averages)
- server-side from Prometheus on the same time axis: CPU, GC pauses,
  goroutines, PG pool, Kafka lag, HPA replica count
- the knee: the step where p99 stops holding
