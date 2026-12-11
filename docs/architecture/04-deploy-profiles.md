# Деплой-профили: full / lite / nano / edge

> **Статус:** принятое решение (ADR от 2026-12-11 в [decisions.md](../decisions.md)) · **Обновлено:** 2026-12-11
> **Суть:** движки инфраструктуры заменяемы по ролям; состав сервисов (12 Go + gateway +
> витрина, сага, outbox, k6, дашборды) — НЕ заменяем и НЕ упрощается ни в одном профиле.
> **Связанное:** [deploy.model.json](./deploy.model.json) — канон полной топологии ·
> [03-deploy-topology.md](./03-deploy-topology.md) — генерируемая проекция ·
> [../../AGENTS.md](../../AGENTS.md) — окружение и порты

## 1. Принцип: роли против движков

Инфраструктура описана четырьмя **ролями**. Роль — это контракт (что делает компонент);
движок — конкретная реализация контракта. Профиль деплоя выбирает движок на каждую роль,
состав сервисов приложения от выбора не зависит.

| Роль | Контракт | Движки по профилям |
|---|---|---|
| **event-bus** | publish/consume событий заказов, at-least-once, дедуп на потребителе | Kafka / Redpanda / NATS JetStream / Nisshi |
| **tracing** | приём OTLP-спанов, поиск и просмотр трейсов | Jaeger all-in-one / Grafana Tempo |
| **metrics** | скрапинг `/metrics`, PromQL, remote-write от k6 | Prometheus / VictoriaMetrics |
| **cache** | RESP-совместимое KV для сессионных корзин | Redis / Valkey |

**Постоянные во всех профилях:** PostgreSQL 17 (один инстанс, 8 баз — консолидация уже
сделана и менять её нельзя), Grafana (единый UI: дашборды + datasource трейсов/метрик),
storefront, gateway, все 12 Go-сервисов, k6, smoke. Логи — `slog` в stdout во всех
профилях (централизованная агрегация — отдельный открытый вопрос, не входит в профили).

**Что меняется в коде: ничего для Kafka-совместимых движков.** Redpanda и Nisshi
реализуют Kafka API — franz-go (`pkg/kafka`) работает без правок. Только NATS
(свой протокол) требует нового адаптера — см. §4.

## 2. Таблица профилей

| Профиль | event-bus | tracing | metrics | cache | Реал RAM* | Целевой VPS | Статус |
|---|---|---|---|---|---|---|---|
| `full` | apache/kafka 3.9 KRaft | jaeger all-in-one | prometheus | redis 7 | ~2.3–2.8 ГБ | 4 ГБ | **текущий** (compose как есть) |
| `lite` | redpanda | tempo | victoriametrics | valkey 8 | ~1.5–1.8 ГБ | 2–3 ГБ | этап D1 |
| `nano` | nats jetstream | tempo | victoriametrics | valkey 8 | ~1.2–1.4 ГБ | 2 ГБ | этап D2 |
| `edge` (эксперимент) | nisshi (состояние в общем Postgres) | tempo | victoriametrics | valkey 8 | замерить | 2 ГБ | этап D3, go/no-go |

\* оценка реала при idle/лайт-нагрузке + ~0.3 ГБ на ОС/Docker; лимиты compose
пересчитываются при реализации каждого этапа; фактические замеры `docker stats` под k6
фиксируются обратно в эту таблицу (см. открытые вопросы).

Лимиты текущего compose: суммарно ~6.0 ГБ (инфра 3.3 + приложение 2.7). Go-сервисы idle
едят ~20–50 МБ каждый — их лимиты (128–256M) в лайт-профилях ужинаются.

## 3. Оркестрация: compose-профили

Один `deploy/docker-compose.yml`, встроенные профили Docker Compose. VPS-деплой —
compose (не k3s: kubelet съедает 0.6–1 ГБ). k3d/kustomize остаётся отдельной историей
(stage 4) и профили не наследует.

| Профиль compose | Включает | Поднять |
|---|---|---|
| `broker-kafka` (default) | kafka | `docker compose up` (как сейчас) |
| `broker-redpanda` | redpanda | `docker compose --profile broker-redpanda up` |
| `broker-nats` | nats | `docker compose --profile broker-nats up` |
| `broker-nisshi` | nisshi | `docker compose --profile broker-nisshi up` |
| `obs-full` (default) | jaeger, prometheus | по умолчанию |
| `obs-lite` | tempo, victoriametrics | `--profile obs-lite` |

Env-ключи выбора движков (читает composition root в `cmd/*`):

| Переменная | Значения | Кто читает |
|---|---|---|
| `BROKER_TYPE` | `kafka` (default) / `nats` | checkout, notifications, analytics |
| `KAFKA_BROKERS` | seed-адрес брокера | те же (адрес один и тот же для kafka/redpanda/nisshi) |
| `NATS_URL` | адрес nats | те же, только при `BROKER_TYPE=nats` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | jaeger:4317 / tempo:4317 | все сервисы через `pkg/obs` (уже env-driven) |
| `PROMETHEUS_URL` / remote-write k6 | prometheus:9090 / victoriametrics:8428 | load-сценарии k6 |

Движки одной роли **взаимоисключающие** (нельзя поднять kafka и nats одновременно);
Grafana, Postgres, сервисы — вне профилей, поднимаются всегда.

## 4. Швы в коде (Clean Arch) — где именно меняется

Архитектурные границы НЕ двигаются; arch.model.json не меняется (pkg/nats разрешён
secondary-адаптерам уже существующей матрицей). Шов такой:

```
internal/usecase/<svc>/port.go     ← ПОРТ (контракт роли): уже существует
pkg/kafka, pkg/nats                ← ОБВЯЗКА клиента движка (транспорт, без доменных знаний)
internal/adapter/secondary/…       ← АДАПТЕР: реализует порт через pkg-обвязку
cmd/<svc>/main.go                  ← COMPOSITION ROOT: выбирает адаптер по BROKER_TYPE
```

### 4.1 Что уже есть

- Порты usecase checkout (catalog/inventory/payments/orders repo/outbox) — изоляция
  транспорта уже канон (`services/checkout/internal/usecase/checkout/port.go`).
- `pkg/kafka` — общая обвязка franz-go: Publisher + consume-цикл с ручными коммитами.
- Adaptеры: `outboxrelay` (checkout, издание outbox-событий), `kafkaconsumer`
  (notifications, analytics).
- Graceful-деградация уже есть: checkout без `KAFKA_BROKERS` стартует с отключённым
  релеем (`cmd/checkout/main.go`).
- Arch-правило «usecase НЕ импортирует pkg/kafka» соблюдается и сохраняется.

### 4.2 Что рефакторим (этап D2, только ради NATS)

1. На шве pkg→adapter вводим узкие интерфейсы издателя и потребителя
   (не в usecase — в pkg или локально в сервисе; usecase-порты НЕ расширяются
   движко-спецификой):

   ```go
   // pkg/eventbus (или эквивалент): контракт транспорта, без Kafka/NATS-типов
   type Publisher interface {
       Publish(ctx context.Context, topic string, key []byte, value []byte, eventType string) error
       Close() error
   }
   type ConsumerGroup interface {
       Subscribe(ctx context.Context, topic string, group string, handler func(ctx context.Context, msg []byte) error) error
       Close() error
   }
   ```

2. `outboxrelay.New(..., publisher *kafka.Publisher, ...)` → принимает интерфейс;
   `kafkaconsumer` аналогично. Реализации: `pkg/kafka` (kafka-api: kafka/redpanda/nisshi)
   и `pkg/nats` (JetStream: natspublisher + natsconsumer на durable consumers).
3. `cmd/*`: `BROKER_TYPE=nats` → собрать nats-адаптеры, иначе kafka-адаптеры.
   По умолчанию — kafka (никаких сюрпризов у существующих пользователей).

### 4.3 Семантика и её отличия по движкам (важно для корректности)

| Гарантия | Kafka/Redpanda/Nisshi | NATS JetStream | Как гасим расхождение |
|---|---|---|---|
| Доставка | at-least-once | at-least-once | одинаково; дедуп обязателен |
| Дедуп на потребителе | по (order_id, event_type) — контракт outbox | то же | уже реализовано, не меняется |
| Per-aggregate порядок | key=order_id → партиция | subjects не дают сквозного порядка по key | адаптер nats: subject per key `hm.orders.events.<orderID>` + дисциплина потребления; точная стратегия фиксируется в коде адаптера и в log/ при реализации D2 |
| Consumer groups | group + ребалансировка | durable consumer (≈1 group на поток) | 1:1 по смыслу |
| Retention/перечитка | партиции, offset | stream retention (age/size/count) | настройки stream = ретеншну topic в full |

Nisshi хранит события в нашем Postgres → нагрузка на диск/PG растёт; лимит PG в
edge-профиле не ужинаем, замер обязателен (см. критерии D3).

## 5. Не-замещаемые позиции (осознанные отказы от замен)

| Компонент | Почему НЕ меняем |
|---|---|
| PostgreSQL 17 | лёгкого полного аналога нет; SQLite-замена убивает резюме-ценность OLTP/Postgres-опыта; тюнинг `shared_buffers=128MB` — максимум для лайт-профилей |
| Grafana | лёгкого значимого аналога нет; единый UI для метрик+трейсов во всех профилях |
| OpenObserve (рассмотрен, отклонён) | «single binary всё-в-одном», но замер ~1 ГиБ на простом сетапе (GH#2711) — НЕ легче связки Tempo+VM (~200–300 МБ), метрики слабее экосистемы Prometheus |
| Fluvio | ~50 МБ и Rust, но свой протокол → третий адаптер; экосистема узкая |
| WarpStream/Bufstream/AutoMQ | diskless-Kafka на S3 — решение для data-lakehouse масштаба, не для VPS; коммерческие |
| k3s на VPS | kubelet 0.6–1 ГБ RAM обнуляет экономию профилей; k8s-история живёт в k3d (stage 4) |
| storefront Next.js | не упрощаем; только сборка `output: "standalone"` (тюнинг, −50–100 МБ RSS) |

## 6. Лицензии движков (для публичной гигиены репо)

| Движок | Лицензия | Нюанс |
|---|---|---|
| Apache Kafka | Apache-2.0 | — |
| Redpanda | BSL 1.1 / Community | бесплатно ≤50 ядер, ключ community-лицензии имеет даты — следить (открытый вопрос) |
| NATS | Apache-2.0 | CNCF graduated |
| Nisshi (ex-Tansu) | Apache-2.0 | ранняя стадия — только edge-профиль |
| Grafana Tempo | AGPL-3.0 | внутреннее использование ок |
| VictoriaMetrics | Apache-2.0 | single-node; cluster-версия — отдельные условия, нам не нужна |
| Valkey | BSD-3 | форк Redis под Linux Foundation (драма лицензий Redis 2024) |
| Jaeger / Prometheus | Apache-2.0 | — |

## 7. Этапы внедрения и критерии приёмки

Каждый этап закрывается по DoD: `make build`, `make vet`, `make test`, `make arch`
(нулевые нарушения), `devst check`, `devst deploy check` — зелёные; запись в log/.

- **D1 — lite (ноль кода):** compose-профили `broker-redpanda` + `obs-lite`
  (redpanda, tempo, victoriametrics, valkey); env-свитчи без изменения Go-кода;
  `make smoke` зелёный на full И lite; дашборды Grafana читают VM; трейсы видны
  через Tempo-datasource; deploy.model.json + канон обновлены под профили.
- **D2 — nano (адаптер NATS):** швы из §4.2, `pkg/nats` + адаптеры, `BROKER_TYPE`;
  compose `broker-nats` + `obs-lite`; smoke зелёный на nano; outbox-события дойдут
  до notifications и analytics; юнит-тесты адаптера (дедуп, graceful shutdown).
- **D3 — edge (эксперимент Nisshi):** compose `broker-nisshi`; замеры k6
  (`make load SCENARIO=checkout.js`) + `docker stats`; go/no-go владельца по результату:
  оставляем профиль, или сносим с записью в decisions.md.
- **D4 — тюнинг (опционально):** storefront standalone; `shared_buffers` через env
  для lite/nano/edge; ужатие лимитов Go-сервисов по фактическим замерам.

## 8. Прецедент для резюме (формулировка)

«В проде подразумевается Apache Kafka; в деплое — 4 профиля: full (Kafka/Jaeger/
Prometheus), lite (Redpanda/Tempo/VictoriaMetrics — в 1.6 раза меньше RAM), nano (NATS
JetStream через ports & adapters, свой адаптер на nats.go) и edge (эксперимент: Nisshi,
Kafka API поверх Postgres). Состав 12 микросервисов, сага, outbox, k6 — одинаковы во
всех профилях; переключение — env + compose profiles, границы — Clean Arch».
