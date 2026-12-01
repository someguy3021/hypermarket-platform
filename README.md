# Hypermarket Platform

Event-driven marketplace: 11 Go microservices (gRPC, Kafka, saga checkout, outbox), Kubernetes, full observability, load-tested with published numbers.

> Educational project inspired by approaches publicly described by Ozon Tech engineers. Single-node k3d deployable on a 4 vCPU / 8 GB machine.

## Status

🚧 In development. Roadmap:

- [x] Skeleton: unified service template + gateway (BFF) + catalog + storefront
- [ ] Core: checkout saga, inventory reservation, idempotency
- [ ] Events: Kafka + outbox + notifications, OpenTelemetry tracing
- [ ] Infra: k3d, kustomize profiles (dev / demo / load), HPA, CI
- [ ] Load testing (k6), Grafana dashboards, numbers in this README
- [ ] Remaining services: auth, reviews, payments (mock), cart, admin, media

## Current stage: what works

`storefront (Next.js) → gateway/BFF (REST) → catalog (gRPC hm.catalog.v1) → Postgres`

- **Unified service template** — every service is built from the same shared
  foundation (`pkg/`): typed env config, structured slog logs with trace IDs,
  OTel OTLP tracing, `/healthz` + `/readyz` probes, `/metrics`, gRPC health
  protocol, panic-recovering interceptors, graceful drain on SIGINT/SIGTERM,
  migrations as an explicit lifecycle step, non-root distroless image.
- **Clean architecture per service** — `domain → usecase (ports) → adapters`;
  the domain layer imports nothing outside the standard library.
- **BFF degradation** — if the catalog is down, the gateway answers
  `200 {"degraded": true}` (`X-Degraded` header) and the storefront shows a
  fallback banner instead of an error page.
- **Keyset pagination** in the catalog (stable under inserts, no OFFSET drift),
  money always in minor units (no floats).

## Quick start (docker compose)

Requires Docker (on this project's Windows dev box: Docker inside WSL2).

```bash
cp .env.example .env
docker compose -f deploy/docker-compose.yml --env-file .env up --build
```

Then:

| What | Where |
|---|---|
| Storefront | http://localhost:3000 |
| Gateway REST API | http://localhost:8090/api/v1/products |
| Catalog gRPC (hm.catalog.v1) | localhost:50051 |
| Trace UI (Jaeger) | http://localhost:16686 |

Smoke checks:

```bash
curl -s http://localhost:8090/api/v1/products | head
# kill the catalog — the storefront keeps rendering (degraded banner):
docker compose -f deploy/docker-compose.yml stop catalog
```

Stop and wipe:

```bash
docker compose -f deploy/docker-compose.yml --env-file .env down -v
```

## Repository layout

```
api/        proto contracts (hm.* packages) + buf config + generated Go
pkg/        shared service foundation: config, obs (logs/tracing), server runtime, postgres
services/   one Go module + Dockerfile per service (clean architecture inside)
storefront/ Next.js 15 + TypeScript + Tailwind 4 (standalone output image)
deploy/     docker-compose (stage 1), k8s manifests come with stage 4
load/       k6 scenarios and results (stage 5)
```

## Services (planned)

gateway · auth/users · catalog · cart · checkout/orders · inventory · payments · reviews · notifications · admin · media *(+ optional analytics)*

## Docs

Architecture diagram, scaling roadmap and load-test methodology appear here as
they are built (stages 4–6).
