# Hypermarket Platform

Event-driven marketplace: 11 Go microservices (gRPC, Kafka, saga checkout, outbox), Kubernetes, full observability, load-tested with published numbers.

> Educational project inspired by approaches publicly described by Ozon Tech engineers. Single-node k3d deployable on a 4 vCPU / 8 GB machine.

## Status

🚧 In development. Roadmap:

- [x] Skeleton: unified service template + gateway (BFF) + catalog + storefront
- [x] Core: checkout saga, inventory reservation, idempotency
- [x] Events: Kafka + outbox + notifications, OpenTelemetry tracing
- [x] Infra: k3d config, kustomize profiles (dev / demo / load), HPA, CI
- [ ] Verified end-to-end numbers (k6), Grafana dashboards wired in README
- [x] All services: auth (JWT+rotation), payments (webhooks), reviews, cart, admin + campaigns, media, analytics

## What works

`storefront (Next.js) → gateway/BFF (REST) → catalog (gRPC) → Postgres`
`gateway → checkout (gRPC) → catalog prices + inventory reservation + mock payment → Kafka (outbox) → notifications`

- **Unified service template** (`pkg/`): typed env config, slog JSON logs with
  trace IDs, OTel OTLP tracing, `/healthz` + `/readyz` + `/metrics` (gRPC and
  HTTP), panic-recovering interceptors, graceful drain, migrations as an
  explicit lifecycle step, non-root distroless images.
- **Clean architecture per service** — `domain → usecase (ports) → adapters`;
  domain layers import nothing outside the standard library.
- **Checkout saga** — idempotency key makes CreateOrder retry-safe (replays
  return the finished order, pending orders resume); price snapshots at
  order time; compensation releases the reservation on a payment decline
  (`PAYMENT_FAILURE_RATE` reproduces the fail branch).
- **Oversell-safe inventory** — all-or-nothing reservation in one
  transaction: `FOR UPDATE` locks in deterministic SKU order, validation
  before any write, one-active-reservation-per-order enforced by a partial
  unique index. `-race` integration tests prove 40 contenders on a single
  unit yield exactly one reservation.
- **Event backbone** — transactional outbox → Kafka relay (at-least-once,
  per-order ordering) → notifications with `(order_id, event_type)`
  dedupe, bounded retries and a DLQ.
- **BFF degradation** — catalog down → `200 {"degraded": true}`; writes are
  never degraded into fake success.

## Quick start (docker compose)

Requires Docker (developed on Windows with Docker inside WSL2).

```bash
cp .env.example .env
docker compose -f deploy/docker-compose.yml --env-file .env up -d --build
bash deploy/smoke.sh   # end-to-end checks incl. degradation + Kafka
```

| What | Where |
|---|---|
| Storefront | http://localhost:3000 |
| Gateway REST API | http://localhost:8090/api/v1/products |
| Order flow | `POST /api/v1/orders` with an `idempotency_key` |
| Jaeger (traces) | http://localhost:16686 |
| Grafana | http://localhost:3001 |
| Prometheus | http://localhost:9091 |

```bash
# stop and wipe
docker compose -f deploy/docker-compose.yml --env-file .env down -v
```

## Quick start (k3d, demo profile)

```bash
k3d cluster create --config deploy/k3d/cluster.yaml
# load images into the cluster, then:
kubectl apply -k deploy/k8s/overlays/demo
```

Gateway :8090, storefront :3000, Jaeger :16686 (NodePorts; see
`deploy/k3d/cluster.yaml`). HPA 2→8 on gateway/checkout/inventory runs in
the demo overlay.

## Load testing

Open-model k6 scenarios live in [`load/`](load/README.md) (arrival rate,
Zipf SKU mix, think time).

**Первый замер (2026-12-13, k6 0.54, FULL):** `checkout.js` (plateau 200 rps) —
успешные запросы быстрые (med 1.45 мс, p95 2.12 мс), но плато не удержано:
86% failed с таймаутами 10 с (gateway→checkout), 84k dropped iterations.
Прогон сделан на деградировавшем WSL2-хосте (ребуты за минуты до старта;
генератор и SUT на одной машине — известная погрешность методики из
load/README). Зафиксирован как degraded-host baseline; воспроизведение на
спокойной машине — открытый вопрос №2. Попутно исправлен баг сценариев
(`exec.scenario.vu` → `exec.vu`): до фикса итерации падали до HTTP.

## Repository layout

```
api/        proto contracts (hm.* packages) + buf config + generated Go
pkg/        shared foundation: config, obs, server runtime, postgres, kafka
services/   one Go module + Dockerfile per service (clean architecture inside)
storefront/ Next.js 15 + TypeScript + Tailwind 4
deploy/     compose stack, k3d config, kustomize base+overlays, grafana/prometheus
load/       k6 scenarios (open model) + methodology
.github/    CI: buf lint+breaking, Go matrix with -race, storefront, images
```

## Services

gateway · auth/users · catalog · cart · checkout/orders · inventory · payments · reviews · notifications · admin · media *(+ optional analytics)*

## Docs

Architecture diagram, scaling roadmap and measured numbers appear here as
the remaining stages land.
