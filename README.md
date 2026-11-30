# Hypermarket Platform

Event-driven marketplace: 11 Go microservices (gRPC, Kafka, saga checkout, outbox), Kubernetes, full observability, load-tested with published numbers.

> Educational project inspired by approaches publicly described by Ozon Tech engineers. Single-node k3d deployable on a 4 vCPU / 8 GB machine.

## Status

🚧 In development. Roadmap:

- [ ] Skeleton: gateway + catalog + storefront
- [ ] Core: checkout saga, inventory reservation, idempotency
- [ ] Events: Kafka + outbox + notifications, OpenTelemetry tracing
- [ ] Infra: k3d, kustomize profiles (dev / demo / load), HPA, CI
- [ ] Load testing (k6), Grafana dashboards, numbers in this README
- [ ] Remaining services: auth, reviews, payments (mock), cart, admin, media

## Services (planned)

gateway · auth/users · catalog · cart · checkout/orders · inventory · payments · reviews · notifications · admin · media *(+ optional analytics)*

## Docs

Full design notes live outside this repo (personal vault). Public docs (architecture diagram, scaling roadmap, load methodology) appear here as they are built.
