# Деплой-топология (фича 18) — GENERATED из deploy.model.json

> **Статус:** генерируемая проекция deploy.model.json (ручные правки детектятся) · **Обновлено:** 2026-12-02

> **Суть:** карта сервисов/маршрутов/ресурсов деплоя — правится через модель (deploy.model.json), не руками.

> <!-- GENERATED-SECTION-START: deploy-topology --> Этот файл генерируется (`devst deploy canon`). Ручные правки — дрейф, check его поймает.

## Сервисы

| Сервис | Образ | Порты (host) | Зависится от | Ресурсы | Healthcheck | Restart |
|---|---|---|---|---|---|---|
| app | registry/app:latest | 8080 | db | db-main | ✓ | unless-stopped |
| db | postgres:16 | 5432 | — | — | — | unless-stopped |

## Маршруты

| Вход | Путь | Сервис | Порт |
|---|---|---|---|
| example.com | /api | app | 8080 |

## Ресурсы

| Ресурс | Kind |
|---|---|
| db-main | db |
