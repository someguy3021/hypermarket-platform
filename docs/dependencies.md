# Зависимости проекта

> Канон (T-64): каждый пакет — с заполненным «Зачем». Отклонённые кандидаты — тоже записи:
> что замещает и почему нет. Проверка: devst deps check. Пустой «Зачем» = незарегистрировано.

| Пакет | Статус | Зачем | Альтернативы (почему нет) | Добавил | Дата |
|---|---|---|---|---|---|
| github.com/google/uuid | активен | Генерация id сущностей (order id, reservation id, notification id) — v7 RFC-4122 | snowflake/ksuid: не нужны сортировка по времени и координация — uuid7 хватил бы, но uuid4 проще и достаточен | агент | 2026-12-02 |
| github.com/jackc/pgx/v5 | активен | Postgres-драйвер всех SQL-сервисов: пул, keyset-запросы, stdlib-коннектор для goose | database/sql+lib/pq: мёртв; sqlx: тонкая надстройка над тем же; pgx нативнее и быстрее | агент | 2026-12-02 |
| github.com/pressly/goose/v3 | активен | Миграции всех БД: один файл up/down, embed.FS в бинарник, `migrate` subcommand как отдельный lifecycle-шаг | golang-migrate: CLI-ориентирован и тяжелей для embed; atlas: лишний движок | агент | 2026-12-02 |
| github.com/someguy3021/hypermarket-platform/api | активен | Сгенерированные hm.* контракты (buf): gRPC-типы и клиенты всех сервисов | — (собственный модуль монорепы) | агент | 2026-12-02 |
| github.com/someguy3021/hypermarket-platform/pkg | активен | Общий фундамент сервисов: obs (slog+OTel), server (health/ready/graceful), config, postgres | — (собственный модуль монорепы) | агент | 2026-12-02 |
| github.com/twmb/franz-go | активен | Kafka-клиент: publisher outbox-релея + consumer-group с ручными коммитами (notifications, analytics) | segmentio/kafka-go: беднее ребалансировка; confluent-kafka-go: cgo/CGO-зависимость | агент | 2026-12-02 |
| go.opentelemetry.io/otel | активен | Трассировка: OTLP-экспорт в Jaeger, пропагация W3C, спаны в usecase'ах | OpenTracing: мёртв; собственный: не нужен — стандарт | агент | 2026-12-02 |
| google.golang.org/grpc | активен | Межсервисный транспорт hm.* контрактов (gateway→catalog/checkout/cart/auth/admin, checkout→inventory/payments) | REST-чейн: больше serialization overhead; connect-go: кандидат, но gRPC каноничнее для Ozon-нарратива | агент | 2026-12-02 |
| github.com/prometheus/client_golang | активен | /metrics всех сервисов (gRPC-гистограммы hm_grpc_*) + счётчики analytics | собственный экспортер: незачем — стандарт де-факто | агент | 2026-12-02 |
| go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc | активен | Автоспаны grpc server/client (StatsHandler) — сквозной трейс через 6+ сервисов | ручные спаны на каждый RPC: boilerplate | агент | 2026-12-02 |
| github.com/go-chi/chi/v5 | активен | HTTP-роутер gateway (REST BFF) + медиа-роуты: лёгкий, stdlib-совместимый middleware | gin/echo: фреймворк-лок; net/http 1.22 patterns: хватает chi-групп для /api/v1 | агент | 2026-12-02 |
| github.com/go-chi/cors | активен | CORS витрины → gateway (браузерные fetch-вызовы корзины/чекaута) | руками OPTIONS-хендлеры: повторяющийся код | агент | 2026-12-02 |
| github.com/golang-jwt/jwt/v5 | активен | HS256 access-токены auth-сервиса и их проверка в gateway | keycloak/ory: вне скоупа учебного проекта; собственный JWT: незачем — стандарт | агент | 2026-12-02 |
| golang.org/x/sync | активен | singleflight: свёртка параллельных одинаковых чтений catalog в один origin-fetch (cache-stampede guard, perf-слой M1) | руки/мапа+мьютекс: ровно тот класс гонок, который singleflight уже решил; errgroup того же модуля уже indirect в графе — стоимость нулевая | агент | 2026-12-21 |
| github.com/nats-io/nats.go | активен | NATS-клиент (pkg/nats): publisher/consumer event-bus роли для nano/edge-профилей (ADR 2026-12-11) | Kafka-API-клиент против NATS: свой протокол — не совместим | агент | 2026-12-21 |
| github.com/nats-io/nats-server/v2 | активен | NATS-сервер в compose (nano/edge профили) — замена Kafka-API движков за роль event-bus | jetstream внутри kafka-движков: другой протокол | агент | 2026-12-21 |
| github.com/cloudwego/eino-ext/components/model/openai | активен | ChatModel-адаптер ассистента под OpenAI-совместимый /v1/chat (inference-гейтвей, llama.cpp/vLLM) | ручной парсинг стриминга/tool-calls: дублирует готовый | агент | 2026-12-21 |
| google.golang.org/protobuf | активен | Рантайм сгенерированных hm.* типов + protojson для админ-прокси | — (обязателен для protobuf/gRPC) | агент | 2026-12-02 |
| golang.org/x/image | активен | Ресайз загруженных картинок media-сервиса до 512px (Catmull-Rom) | imaging (инфраро): тот же функционал, x/image — официальный | агент | 2026-12-02 |
| golang.org/x/crypto | активен | bcrypt для паролей auth-сервиса | argon2: сильнее, но bcrypt — проверенный дефолт для учебного проекта | агент | 2026-12-02 |
| github.com/redis/go-redis/v9 | активен | Корзины анонимных сессий (TTL 7д, JSON-документ на сессию) + L2-кэш catalog (perf-слой M2: карточки/листинги/поиск в Redis/Valkey) | redigo: беднее API; memcached: нет структур | агент | 2026-12-02 |
| github.com/alicebob/miniredis/v2 | активен | Юнит-тесты L2-кэша catalog: RESP-совместимый Redis в памяти — TTL/флаш/round-trip без живого контейнера | интеграционные против живого redis: медленнее и привязаны к compose; ручной мок: гонки протокола не поймает | агент | 2026-12-21 |
| github.com/caarlos0/env/v11 | активен | Типизированный env→config всех сервисов с дефолтами | viper: тяжёл (yaml/toml не нужны — env-only); руками os.Getenv: boilerplate и ошибки типов | агент | 2026-12-02 |
| go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp | активен | Спаны HTTP-сервера (пробы, /media, gateway-роуты) — единый трейс с gRPC | ручные спаны на каждый хендлер: boilerplate | агент | 2026-12-02 |
| go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc | активен | Экспорт спанов в Jaeger (OTLP gRPC :4317) | HTTP-экспортер: gRPC быстрее; stdout: только отладка | агент | 2026-12-02 |
| go.opentelemetry.io/otel/sdk | активен | TracerProvider: batcher, parent-based sampling, resource | — (обязателен для OTel) | агент | 2026-12-02 |
| github.com/cloudwego/eino | активен | Оркестрация мозга ассистента (services/assistant): граф ChatModel + ToolsNode для T1/T2 tool-циклов; прод-проверенный Go-фреймворк (CloudWeGo) | собственный рукописный цикл: меньше зависимостей, но переизобретает граф/потоки/стриминг; LangChainGo: беднее типизация графов | агент | 2026-12-15 |
| github.com/modelcontextprotocol/go-sdk | активен | MCP-сервер cmd/assistant-mcp: экспорт инструментов ассистента (search/get/stock/validate_pc_build) как stdio-MCP поверхности (этап Ф3) — официальный SDK | самописный JSON-RPC поверх stdio: протокол движется, SDK поддерживает спеку; LiteLLM-прокси: другой слой | агент | 2026-12-15 |
| github.com/cloudwego/eino-ext | активен | Адаптер ChatModel под OpenAI-совместимый API (components/model/openai) — единственная ручка к inference-гейтвею | ручной HTTP-клиент: дублирует стриминг/tool-call парсинг, который eino-ext уже умеет | агент | 2026-12-15 |
| go.opentelemetry.io/otel/trace | активен | API спанов в usecase'ах (obs.Span) — без прямого SDK-импорта в домен | — (обязателен для OTel API) | агент | 2026-12-02 |
| @mui/material | активен | UI-кит витрины (MUI v9): энтерпрайз-компоненты (Button/Card/TextField/Select/Fab), тема под озоновский #005bff в storefront/theme.ts — единый источник бренда | shadcn/ui: «собери сам», не batteries-included; AntD: тот же cssinjs-фрикшн, типы/экосистема слабее | агент | 2026-12-17 |
| @mui/material-nextjs | активен | Интеграция MUI с Next.js App Router: AppRouterCacheProvider (SSR-гидрация Emotion, без FOUC) | ручной emotion-cache провайдер: boilerplate и грабли гидрации | агент | 2026-12-17 |
| @emotion/react, @emotion/styled, @emotion/cache | активен | Обязательный стайл-рантайм MUI v9 (peer-зависимости) | — (обязателен для MUI) | агент | 2026-12-17 |
| oxlint | активен | Линтер витрины (Rust, oxc): стилевые правила и quickfix; границы FSD-слоёв енфорсит devst arch (fsd-пресет), oxlint — скорость и дев-луп | eslint: медленнее и тяжелея конфигурация — решение владельца (2026-12-17) | агент | 2026-12-17 |
| pnpm (packageManager) | активен | Единственный пакет-менеджер витрины: pnpm-lock.yaml, строгие графы зависимостей, быстрый store | npm: владельцем запрещён (2026-12-17); yarn: второй стандарт незачем | агент | 2026-12-17 |
| sharp (витрина) | активен | Трансформер next/image: PNG/SVG каталога → AVIF/WebP по Accept (фича 14.8, perf-слой M3); обязателен для прод-оптимизации standalone | squoosh: выпилен из Next; canvas/wasm: медленнее и тяжелее | агент | 2026-12-21 |
| nginx (edge, образ 1.27-alpine) | активен | Edge-слой compose (perf-слой M3): proxy_cache медиа/статики, единый фронт :3000; в M4 — sticky `upstream hash $cookie` | traefik: нет полноценного OSS edge-кэша; envoy: тяжелея для роли фронта | агент | 2026-12-21 |
