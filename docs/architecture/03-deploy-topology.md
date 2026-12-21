# Деплой-топология (фича 18) — GENERATED из deploy.model.json

> **Статус:** генерируемая проекция deploy.model.json (ручные правки детектятся) · **Обновлено:** 2026-12-21

> **Суть:** карта сервисов/маршрутов/ресурсов деплоя — правится через модель (deploy.model.json), не руками.

> <!-- GENERATED-SECTION-START: deploy-topology --> Этот файл генерируется (`devst deploy canon`). Ручные правки — дрейф, check его поймает.

## Сервисы

| Сервис | Образ | Порты (host) | Зависится от | Ресурсы | Healthcheck | Restart |
|---|---|---|---|---|---|---|
| postgres | pgvector/pgvector:pg17 | 5433 | — | — | ✓ | unless-stopped |
| kafka | apache/kafka:3.9.0 | 9092 | — | — | ✓ | unless-stopped |
| jaeger | jaegertracing/all-in-one:1.62.0 | 4317, 16686 | — | — | ✓ | unless-stopped |
| prometheus | prom/prometheus:v2.54.1 | 9090 | — | — | ✓ | unless-stopped |
| grafana | grafana/grafana:11.2.0 | 3001 | — | — | ✓ | unless-stopped |
| catalog | hm-catalog:dev | 50051, 8081 | postgres | db-catalog | ✓ | unless-stopped |
| inventory | hm-inventory:dev | 50052, 8082 | postgres | db-inventory | ✓ | unless-stopped |
| checkout | hm-checkout:dev | 50053, 8083 | postgres, catalog, inventory, payments | db-orders | ✓ | unless-stopped |
| payments | hm-payments:dev | 50057, 8087 | postgres | db-payments | ✓ | unless-stopped |
| reviews | hm-reviews:dev | 50058, 8088 | postgres | db-reviews | ✓ | unless-stopped |
| cart | hm-cart:dev | 50055, 8085 | — | redis-cart | ✓ | unless-stopped |
| notifications | hm-notifications:dev | 50054, 8084 | postgres | db-notifications | ✓ | unless-stopped |
| analytics | hm-analytics:dev | 50060, 8092 | postgres | db-analytics | ✓ | unless-stopped |
| media | hm-media:dev | 8093 | — | — | — | unless-stopped |
| inference | hm-inference:dev | 8091 | — | — | ✓ | unless-stopped |
| serving-t1 | ghcr.io/ggml-org/llama.cpp:server-cuda | 18080 | — | — | — | unless-stopped |
| serving-t2 | vllm/vllm-openai:latest | 18001 | — | — | — | unless-stopped |
| assistant-py | hm-assistant-py:dev | 50062 | catalog, inference | — | ✓ | unless-stopped |
| assistant | hm-assistant:dev | 50061, 8090 | catalog, inventory, inference | — | ✓ | unless-stopped |
| auth | hm-auth:dev | 50056, 8086 | postgres | db-auth | ✓ | unless-stopped |
| admin | hm-admin:dev | 50059, 8089 | checkout, inventory, notifications | — | ✓ | unless-stopped |
| gateway | hm-gateway:dev | 8080 | catalog, checkout, cart, auth, admin, assistant | — | ✓ | unless-stopped |
| storefront | hm-storefront:dev | — | gateway | — | ✓ | unless-stopped |
| redis | redis:7-alpine | 6379 | — | — | ✓ | unless-stopped |
| redpanda | docker.redpanda.com/redpandadata/redpanda:v24.2.7 | 9092 | postgres | — | ✓ | unless-stopped |
| tempo | grafana/tempo:2.6.1 | 4317 | — | — | ✓ | unless-stopped |
| victoriametrics | victoriametrics/victoria-metrics:v1.158.0 | 8428 | — | — | ✓ | unless-stopped |
| valkey | valkey/valkey:8-alpine | — | — | — | ✓ | unless-stopped |
| nats | nats:2.10-alpine | 4222 | — | — | ✓ | unless-stopped |
| nisshi | ghcr.io/nisshi-io/nisshi:latest | 9092 | postgres | — | — | unless-stopped |
| edge | nginx:1.27-alpine | 3000 | storefront, gateway, media | — | — | unless-stopped |

## Маршруты

| Вход | Путь | Сервис | Порт |
|---|---|---|---|
| localhost | / | edge | 80 |
| localhost | /api | edge | 80 |

## Ресурсы

| Ресурс | Kind |
|---|---|
| db-catalog | db |
| db-orders | db |
| db-inventory | db |
| db-payments | db |
| db-reviews | db |
| db-notifications | db |
| db-auth | db |
| db-analytics | db |
| redis-cart | cache |
| kafka-events | queue |
| nats-events | queue |
