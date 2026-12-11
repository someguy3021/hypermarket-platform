# Деплой-топология (фича 18) — GENERATED из deploy.model.json

> **Статус:** генерируемая проекция deploy.model.json (ручные правки детектятся) · **Обновлено:** 2026-12-11

> **Суть:** карта сервисов/маршрутов/ресурсов деплоя — правится через модель (deploy.model.json), не руками.

> <!-- GENERATED-SECTION-START: deploy-topology --> Этот файл генерируется (`devst deploy canon`). Ручные правки — дрейф, check его поймает.

## Сервисы

| Сервис | Образ | Порты (host) | Зависится от | Ресурсы | Healthcheck | Restart |
|---|---|---|---|---|---|---|
| postgres | postgres:17-alpine | 5432 | — | — | ✓ | unless-stopped |
| kafka | apache/kafka:3.9.0 | 9092 | — | — | ✓ | unless-stopped |
| jaeger | jaegertracing/all-in-one:1.62.0 | 4317, 16686 | — | — | ✓ | unless-stopped |
| prometheus | prom/prometheus:v2.54.1 | 9090 | — | — | ✓ | unless-stopped |
| grafana | grafana/grafana:11.2.0 | 3001 | prometheus | — | ✓ | unless-stopped |
| catalog | hm-catalog:dev | 50051, 8081 | postgres, jaeger | db-catalog | ✓ | unless-stopped |
| inventory | hm-inventory:dev | 50052, 8082 | postgres, jaeger | db-inventory | ✓ | unless-stopped |
| checkout | hm-checkout:dev | 50053, 8083 | postgres, catalog, inventory, payments, kafka, jaeger | db-orders | ✓ | unless-stopped |
| payments | hm-payments:dev | 50057, 8087 | postgres, jaeger | db-payments | ✓ | unless-stopped |
| reviews | hm-reviews:dev | 50058, 8088 | postgres, jaeger | db-reviews | ✓ | unless-stopped |
| cart | hm-cart:dev | 50055, 8085 | redis, jaeger | redis-cart | ✓ | unless-stopped |
| notifications | hm-notifications:dev | 50054, 8084 | postgres, kafka, jaeger | db-notifications | ✓ | unless-stopped |
| analytics | hm-analytics:dev | 50060, 8092 | postgres, kafka, jaeger | db-analytics | ✓ | unless-stopped |
| auth | hm-auth:dev | 50056, 8086 | postgres, jaeger | db-auth | ✓ | unless-stopped |
| admin | hm-admin:dev | 50059, 8089 | checkout, inventory, notifications, jaeger | — | ✓ | unless-stopped |
| gateway | hm-gateway:dev | 8080 | catalog, checkout, cart, auth, admin, jaeger | — | ✓ | unless-stopped |
| storefront | hm-storefront:dev | 3000 | gateway | — | ✓ | unless-stopped |
| redis | redis:7-alpine | 6379 | — | — | — | unless-stopped |

## Маршруты

| Вход | Путь | Сервис | Порт |
|---|---|---|---|
| localhost | /api | gateway | 8080 |
| localhost | / | storefront | 3000 |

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
