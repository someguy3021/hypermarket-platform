# Hypermarket Platform

Event-driven marketplace — your own Ozon, in miniature: **14 Go microservices**
(12 core + inference & assistant of the AI-consultant stage; gRPC, Kafka, saga
checkout with compensations, transactional outbox), Kubernetes
(k3d), full observability, load-tested — and a real storefront on Next.js + MUI.

> Educational project inspired by approaches publicly described by Ozon Tech
> engineers. Single-node k3d deployable on a 4 vCPU / 8 GB machine.

<p align="center">
  <a href="LICENSE"><img alt="License: CC BY-NC-ND 4.0" src="https://img.shields.io/badge/License-CC%20BY--NC--ND%204.0-lightgrey"></a>
</p>

<p align="center">
  <a href="docs/screenshots/01-home-catalog.png"><img src="docs/screenshots/01-home-catalog.png" alt="Storefront catalog" width="720"></a>
</p>

## The storefront

A working shop, not a wireframe — and it works on your phone, in the dark:

- **Light and dark themes** with a header toggle, system preset and no flash
  on load; every color lives in one MUI palette.
- **Mobile app experience**: bottom tab bar, burger drawer with the live
  category tree, sticky app bar — the desktop layout stays untouched.
- **Checkout that ships**: delivery via pickup points (a seeded network with
  a live picker) or courier with ETA, promo codes (`OZON10`, `WELCOME5`),
  and the saga status rail on the order page.
- **Trust surfaces**: reviews with verified-buyer badges and helpful votes,
  similar products (pgvector embeddings), often-ordered-with blocks
  (real co-occurrence over past orders), favorites, comparison table and
  recently-viewed history.
- **AI consultant** floating on every page — SSE chat over the assistant
  service, degrading to catalog search when no LLM upstream is available.
- **Skeleton loaders and snackbar toasts** everywhere, an Inter typographic
  system and MUI Icons instead of emoji.

UI kit is **MUI v9** themed to the marketplace brand, structured as
**Feature-Sliced Design** layers (enforced by the arch model), linted by
**oxlint** (zero-warnings baseline), covered by Playwright e2e against the
live stack.

| | |
|---|---|
| <a href="docs/screenshots/02-product-card.png"><img src="docs/screenshots/02-product-card.png" alt="Product card" width="100%"></a> | <a href="docs/screenshots/03-cart.png"><img src="docs/screenshots/03-cart.png" alt="Cart" width="100%"></a> |
| *Product card: gallery, attributes, reviews* | *Cart → checkout page → saga* |
| <a href="docs/screenshots/dark/01-home.png"><img src="docs/screenshots/dark/01-home.png" alt="Dark theme" width="100%"></a> | <a href="docs/screenshots/mobile/01-home.png"><img src="docs/screenshots/mobile/01-home.png" alt="Mobile" width="45%"></a> |
| *Dark theme (system preset + toggle)* | *Mobile: tab bar, drawer, skeletons* |

## What works

`storefront (Next.js) → gateway/BFF (REST) → catalog (gRPC) → Postgres`
`gateway → checkout (gRPC) → catalog prices + inventory reservation + payments → Kafka (outbox) → notifications`

- **Checkout saga** — idempotency key makes CreateOrder retry-safe (replays
  return the finished order, pending orders resume); price snapshots at order
  time; compensation releases the reservation on a payment decline
  (`PAYMENT_FAILURE_RATE` reproduces the fail branch).
- **Oversell-safe inventory** — all-or-nothing reservation in one transaction:
  `FOR UPDATE` locks in deterministic SKU order, validation before any write,
  one-active-reservation-per-order enforced by a partial unique index. `-race`
  integration tests prove 40 contenders on a single unit yield exactly one
  reservation.
- **Event backbone** — transactional outbox → Kafka relay (at-least-once,
  per-order ordering) → notifications with `(order_id, event_type)` dedupe,
  bounded retries and a DLQ.
- **BFF degradation** — catalog down → `200 {"degraded": true}` with a banner
  on the storefront; writes are never degraded into fake success.
- **Unified service template** (`pkg/`): typed env config, slog JSON logs with
  trace IDs, OTel OTLP tracing, `/healthz` + `/readyz` + `/metrics` (gRPC and
  HTTP), panic-recovering interceptors, graceful drain, migrations as an
  explicit lifecycle step, non-root images.
- **Seller platform** — merchants own products (merchant_id snapshots ride
  the checkout saga), role-guarded seller API on the gateway, and the full
  cabinet above; the commission is a per-line snapshot, so tariff changes
  never rewrite financial history.
- **Clean architecture per service** — `domain → usecase (ports) → adapters`;
  domain layers import nothing outside the standard library. The storefront
  follows Feature-Sliced Design — and **both boundaries are enforced by the
  same tool** (`devst arch check`) against the code graph, not by hope.

## Project in numbers

Measured by `devst code-stats` / `go tool cover` over the merged unit +
integration profiles (2026-12-18).

**Codebase** — 627 files, ~70.7k lines (58.4k code):

| Part | Files | Lines | Code lines |
|---|---|---|---|
| Go (14 services + api contracts + pkg) | 248 | 45.2k | 36.0k |
| TypeScript storefront (Next.js 15, FSD) | 91 | 7.7k | 6.8k |
| Python (assistant-py, double AI implementation) | 21 | 2.8k | 2.3k |
| SQL (30 goose migrations + init) | 33 | 1.0k | 0.8k |
| Compose/k8s/CI (yaml) | 27 | 2.0k | 1.9k |
| Docs (dev-standard, RU) | 28 | 3.7k | 3.1k |
| Contracts | 11 proto packages | — | — |

**Tests** — 53 test files, 8.5k lines (test-to-code ratio 0.18):

| Suite | Count | Layer |
|---|---|---|
| Go unit tests (domain / usecase / handlers / bufconn-gRPC) | 190 funcs in 37 files | domain → usecase → adapters |
| Integration suites (scratch DBs, live SQL) | 3 services + runner | persistence |
| Playwright e2e (live compose stack) | 34 scenarios | end-to-end |
| Vitest storefront slices | 21 tests | frontend units |
| Smoke (checkout saga + degradation + Kafka) | 13 checks | release gate |

**Statement coverage** (testable core = everything except generated proto
clients and `cmd/` composition roots; merge folds duplicates — T0 done):

| Layer | Coverage | Target* |
|---|---|---|
| domain | **83.6%** | ≥90% |
| usecase | **71.8%** | ≥80% |
| primary adapters | **55.8%** | ≥65% |
| pkg | **36.4%** | ≥75% |
| secondary adapters | **16.4%** | ≥55% |
| integration-covered modules | inventory 60.8% · reviews 53.8% · catalog 47.8% · checkout 33.0% (module) | — |
| **testable core, total** | **42.0%** (23.0% incl. gen/cmd) | **≥60%** |

\* Targets from the [test coverage grand plan](docs/roadmap/test-coverage-grand-plan.md)
(T0–T8). T0 landed the truthful merge + per-layer thresholds in `devst.json`;
T1–T5 landed handler/wire/integration/domain suites across gateway, catalog,
checkout, reviews, cart, notifications, payments and pkg. Remaining tails:
admin/media/auth grpc primaries, kafka/nats wrappers, e2e smoke/full split.

## Quality gates

| Gate | What it does |
|---|---|
| CI (GitHub Actions) | buf lint + breaking-change checks, Go matrix with `-race`, storefront typecheck + lint + build, docker images |
| `devst arch check` | Clean Arch edges per service + FSD layer edges in the storefront, on the code graph |
| `deploy/smoke.sh` | end-to-end against the live stack: checkout saga incl. the insufficient-stock branch, degradation, Kafka |
| Go tests (`make test`) | 190 test functions in 37 files: domain invariants, usecase flows over port fakes, bufconn gRPC (real proto contract, in-process), handler tests through the real router |
| Integration (`deploy/integration-tests.sh`) | catalog / checkout / inventory suites against scratch databases on the compose network (migrations self-applied; demo data untouched) |
| Playwright e2e (`pnpm e2e`) | 34 scenarios over the live stack (catalog, search, cart, checkout, auth, SEO, chat + the full seller cabinet: boost, finance, banners, Q&A) |
| Vitest (`pnpm test`) | storefront slice units: money formatting, RU slug transliteration, session seeding, seller API helpers |
| Coverage (`make coverage`) | per-module profiles + integration profiles merged; thresholds per layer in `devst.json` — see *Project in numbers* |
| oxlint + `tsc --noEmit` | storefront lint (0 warnings baseline) and types |

## Quick start (docker compose)

Requires Docker (developed on Windows with Docker inside WSL2).

```bash
cp .env.example .env
make stack-up          # waits for docker → compose up → waits for postgres healthy
bash deploy/smoke.sh   # end-to-end checks incl. degradation + Kafka
```

or the plain compose form:

```bash
docker compose -f deploy/docker-compose.yml --env-file .env up -d --build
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
make stack-stop        # graceful stop (clean postgres checkpoint)
docker compose -f deploy/docker-compose.yml --env-file .env down -v   # stop and wipe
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
Zipf SKU mix, think time). **First run (2026-12-13, k6 0.54, FULL profile):**
`checkout.js` at a 200 rps plateau — successful requests were fast
(med 1.45 ms, p95 2.12 ms), but the plateau was not held: 86% failed with
10 s gateway→checkout timeouts, 84k dropped iterations. The run happened on a
degraded WSL2 host (reboots minutes before the start; generator and SUT share
one machine — a known methodology caveat from load/README). Kept as a
degraded-host baseline; reproducing on a quiet machine is an open question.

## Perf layer — the "advanced engineer" step

Beyond optimized code: a three-level caching + edge architecture
([grand plan](docs/roadmap/perf-layer-grand-plan.md), ADR 2026-12-21),
measured A/B with k6 at ~1370 req/s (~2000 req/s peak on the hot path):

| Level | What it is | Measured effect |
|---|---|---|
| **L1** | In-process expirable LRU + singleflight in catalog (`inproccache`) — collapses a hot-key stampede into one origin fetch | **0 load-test failures** (was 200), p95 6.65 → 3.89 ms, PG sees **~4 qps instead of ~2000** at the same load; 400 hot requests = 6 PG transactions |
| **L2** | Shared Redis/Valkey layer (`rediscache` decorator) + event-driven invalidation: every write publishes `catalog.product.changed` to the bus, every replica flushes its caches | Catches L1 expirations before the origin (2–3 hits/s at 2000 req/s); lost events self-heal by TTL |
| **Edge** | nginx OSS front door (`deploy/nginx/edge.conf`): media + immutable build assets from proxy_cache (`x-cache: HIT`), AVIF/WebP via next/image + sharp | Feature 14.4 (CDN/caching) and 14.8 (modern formats) closed; verified live |
| **LB + sticky** | `ip_hash` storefront upstream with runtime DNS (compose); `sessionAffinity: ClientIP` on catalog in k8s | Chaos-verified: killing the sticky replica mid-run — **0 client errors** (transparent re-pin to the survivor) |

Cache health is observable: Grafana dashboard **"Perf layers — cache
health"** (L1/L2 hit-miss, origin qps, in-flight origin fetches, evictions).

## Status

🚧 In development. Roadmap:

- [x] Skeleton: unified service template + gateway (BFF) + catalog + storefront
- [x] Core: checkout saga, inventory reservation, idempotency
- [x] Events: Kafka + outbox + notifications, OpenTelemetry tracing
- [x] Infra: k3d config, kustomize profiles (dev / demo / load), HPA, CI
- [x] All services: auth (JWT+rotation), payments (webhooks), reviews, cart, admin + campaigns, media, analytics
- [x] Storefront as a real shop: product cards, reviews, orders, auth, SEO, screenshots in-tree
- [x] Seller platform (Ozon Seller-class cabinet): merchants, FBS order tracking, commission finance report, paid boost, self-serve banners, review replies + buyer Q&A
- [x] Perf layer (advanced-engineering step): L1/L2 cache + event-driven invalidation, nginx edge, sticky LB — A/B-measured, chaos-verified ([perf-layer-grand-plan.md](docs/roadmap/perf-layer-grand-plan.md))
- [ ] Test coverage grand plan (T0–T8): truthful merge, per-layer thresholds — [test-coverage-grand-plan.md](docs/roadmap/test-coverage-grand-plan.md)
- [ ] Verified end-to-end numbers (k6) on a quiet host, Grafana dashboards wired in README
- [ ] AI assistant on the storefront (chat consultant; inference gateway + Go/Python double implementation — design done, phase 1)

## Repository layout

```
api/        proto contracts (hm.* packages) + buf config + generated Go
pkg/        shared foundation: config, obs, server runtime, postgres, kafka
services/   one Go module + Dockerfile per service (clean architecture inside)
storefront/ Next.js 15 + TypeScript + MUI v9, FSD layers, oxlint, Playwright e2e
deploy/     compose stack, k3d config, kustomize base+overlays, grafana/prometheus
load/       k6 scenarios (open model) + methodology
docs/       dev-standard docs: architecture model, decisions, session log, screenshots
.github/    CI: buf lint+breaking, Go matrix with -race, storefront, images
```

## Services

gateway · auth/users · catalog · cart · checkout/orders · inventory · payments · reviews · notifications · admin · media · analytics *(+ inference and assistant modules staged for phase 1)*

## Demo access

The compose stack seeds demo data: 75 products with artwork and attributes,
reviews with ratings, promo codes, a pickup-point network and three ready
accounts (registration also works — it creates a `buyer`):

| Login | Password | Role | Unlocks |
|---|---|---|---|
| `demo` | `password123` | buyer | order history, verified-buyer reviews, Q&A on product cards, cart merge on sign-in |
| `seller` | `password123` | seller | `/seller` — the Ozon Seller-class cabinet (see below) |
| `admin` | `password123` | admin | `/admin` — live orders, notifications, campaign CRUD |

Promo codes for the checkout: **OZON10** (−10%), **WELCOME5** (−5%).

### Seller cabinet (`/seller`)

Sign in as `seller` and the storefront grows a full Ozon Seller-class
cabinet (screenshot set in `docs/screenshots/dark/seller/`):

- **Дашборд** — 30-day paid revenue, order count, top-3 SKUs (SQL rollup);
- **Заказы** — merchant order lines with FBS shipping control
  (`Собирается → Собран → Отгружен`), which the buyer sees live on the
  order page;
- **Товары** — create product cards, edit prices, one-click paid boost
  («В топ на 7 дней» — the storefront home feed leads with promoted cards);
- **Финансы** — the commission report: per-line platform fee frozen at
  order time (15% demo tariff), totals over all paid lines, CSV export
  (UTF-8 BOM, Excel-ready);
- **Реклама** — self-serve carousel banners on the storefront home with
  honest impression / click / CTR counters;
- **Отзывы / Q&A** — answer every review and buyer question; answers are
  public on the product card.

## Docs

- [`docs/README.md`](docs/README.md) — documentation map and the "now" panel
- [`docs/architecture/`](docs/architecture/) — arch model (Clean Arch + FSD, enforced), deploy topology and profiles
- [`docs/decisions.md`](docs/decisions.md) — decision log (mini-ADRs, newest first)
- [`docs/log/`](docs/log/) — per-session work log

## License

Released under the [CC BY-NC-ND 4.0](LICENSE) license: you are welcome to
read, study and evaluate the project, but copying, modification and
commercial use are not permitted.
