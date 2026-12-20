# Деплой-профили: full / lite / nano / edge

> **Статус:** принятое решение (ADR от 2026-12-11 в [decisions.md](../decisions.md)) · **Обновлено:** 2026-12-20
> **Суть:** движки инфраструктуры заменяемы по ролям; состав сервисов (14 Go-сервисов:
> 12 core + inference/assistant AI-этапа, + витрина, сага, outbox, k6, дашборды) —
> НЕ заменяем и НЕ упрощается ни в одном профиле.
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
storefront, все 14 Go-сервисов, k6, smoke. Логи — `slog` в stdout во всех
профилях (централизованная агрегация — отдельный открытый вопрос, не входит в профили).

**Что меняется в коде: ничего для Kafka-совместимых движков.** Redpanda и Nisshi
реализуют Kafka API — franz-go (`pkg/kafka`) работает без правок. Только NATS
(свой протокол) требует нового адаптера — см. §4.

## 2. Таблица профилей

| Профиль | event-bus | tracing | metrics | cache | Реал RAM* | Целевой VPS | Статус |
|---|---|---|---|---|---|---|---|
| `full` | apache/kafka 3.9 KRaft | jaeger all-in-one | prometheus | redis 7 | ~2.3–2.8 ГБ | 4 ГБ | **PASS** (smoke 2026-12-12) |
| `lite` | redpanda | tempo | victoriametrics | valkey 8 | ~1.5–1.8 ГБ | 2–3 ГБ | **PASS** (smoke 2026-12-12) |
| `nano` | nats jetstream | tempo | victoriametrics | valkey 8 | ~1.2–1.4 ГБ | 2 ГБ | **PASS** (smoke 2026-12-12) |
| `edge` (эксперимент) | nisshi (состояние в общем Postgres) | tempo | victoriametrics | valkey 8 | замерить | 2 ГБ | smoke-fail на событиях — preliminary no-go, за владельцем (№6) |

\* оценка реала при idle/лайт-нагрузке + ~0.3 ГБ на ОС/Docker; лимиты compose
пересчитываются при реализации каждого этапа; фактические замеры `docker stats` под k6
фиксируются обратно в эту таблицу (см. открытые вопросы).

**k6 baseline (2026-12-13, FULL, деградировавший хост):** checkout.js plateau
200 rps не удержан — 86% failed (таймауты 10 с gateway→checkout), успешные
запросы med 1.45 мс / p95 2.12 мс; исправлен баг сценариев (`exec.vu`).
Повтор на спокойном хосте — открытый вопрос №2.

**Замерено live (docker stats, 2026-12-11/12, WSL2):** kafka 468–546 MiB ·
redpanda 81–124 MiB · postgres 32–119 MiB · tempo 20–23 MiB · victoriametrics
7.6–8.5 MiB · valkey 3.6–5.9 MiB · nats 5.7–6.7 MiB · jaeger 8.5–9 MiB ·
prometheus 22–29 MiB · grafana 54–62 MiB · redis 3.7–7 MiB · Go-сервисы
3.5–17 MiB каждый · storefront 17–38 MiB. Оценки подтверждены: движки lite
суммарно на порядок легче kafka-стека; главный кит full — JVM брокера.

**Замерено live (docker stats, 2026-12-15, FULL, после Ф1–Ф3, idle):** полный стек
21 контейнер — суммарно ~850 МБ usage при лимитах ~6.2 ГБ. Assist-пара встала
в бюджет: assistant 3.9 МБ / 192М, inference 3.2 МБ / 128М. Infra: kafka 511
МБ / 768М (по-прежнему главный кит — 60% всего), postgres 70 МБ / 1Г, grafana
49 МБ, prometheus 25 МБ, jaeger 8.7 МБ, redis 4.4 МБ. Go-сервисы 3.9–19 МБ
каждый, storefront 34 МБ. Полный профиль с запасом держит 2 ГБ VPS только без
JVM-брокера — вывод про профили lite/nano подтверждён вторым замером.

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
| Per-aggregate порядок | key=order_id → партиция | subjects не дают сквозного порядка по key | выбрано «один subject hm.orders.events» (D2, smoke PASSED 2026-12-12): потребители дедуп-толерантны, сквозной порядок ослаблен осознанно; переоценить subject-per-key после k6-нагрузки на nano |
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

## 7. Общая механика переключения (единая для всех профилей)

Проблемы, которые надо решить ОДИН раз, чтобы профили не воевали друг с другом:

1. **Выбор профиля — env-файлы + `COMPOSE_PROFILES`** (официальный механизм compose).
   Файлы: `.env` (full), `.env.lite`, `.env.nano`, `.env.edge`; внутри каждого —
   `COMPOSE_PROFILES=…`, `BROKER_TYPE`, адреса движков. Makefile: цель принимает
   `ENV?=…env` и прокидывает в `--env-file`. `.env.example` получает дефолт
   `COMPOSE_PROFILES=broker-kafka,obs-full` → поведение `docker compose up`
   для существующих пользователей не меняется.
2. **Сетевые псевдонимы вместо имён сервисов.** Kafka-api движки (kafka,
   redpanda, nisshi) — все с алиасом `eventbus` и слушателем :9092 →
   `KAFKA_BROKERS=eventbus:9092` — константа для full/lite/edge. Valkey — алиас
   `redis` → `REDIS_ADDR=redis:6379` не меняется. NATS — свой алиас `nats`.
3. **depends_on-политика.** Compose может авто-активировать профиль сервиса,
   на которого ссылается `depends_on` активного сервиса — это включило бы kafka
   в lite-стеке. Поэтому: убрать `depends_on: kafka` у checkout/notifications/
   analytics; убрать `depends_on: prometheus` у grafana (датасорсы с красным
   состоянием tolerated — Grafana стартует без живого бэкенда). Порядок старта
   относительно брокера — через `restart: unless-stopped` на сервисах приложения
   (deploy.model.json это уже декларирует; compose-файл сегодня не определяет
   restart — подтянуть на D1: fast-fail `pkg/kafka` при недоступном брокере +
   рестарт = корректный boot-порядок без depends_on).
4. **Smoke развязывается от движка.** Сегодня `deploy/smoke.sh:76` делает
   `docker exec hypermarket-kafka-1 kafka-console-consumer.sh` — прибит к имени
   контейнера и Kafka-CLI. Замена: events-проверка через одноразовый контейнер
   `apache/kafka` против `eventbus:9092` (работает для kafka, redpanda И nisshi —
   все говорят Kafka API); для nano — отдельная ветка через `natsio/nats-box`
   (`nats sub`/JetStream). Имя движка берётся из env (`BROKER_TYPE`).
5. **deploy.model.json — надмножество.** Модель описывает ВСЕ движки (добавляются
   redpanda/tempo/victoriametrics/valkey/nats/nisshi как сервисы); профиль — свойство
   compose-запуска, не модели. После каждого этапа: `devst deploy canon` + check.
   `route:orphan`-предупреждения у инфры — тот же легальный паттерн, что у текущих
   postgres/jaeger (disabledRules-гигиена — отдельным мелким шагом, не блокирует).
6. **k6 remote-write.** Уже был подключён целью `make load-rw` (сеть стека + 
   `K6_PROMETHEUS_RW_SERVER_URL`); на D1 она стала профиль-осведомлённой: URL берётся
   из `K6_RW_URL` env-файла профиля (prometheus:9090 в full, victoriametrics:8428
   в lite/nano/edge — VM принимает Prometheus remote-write нативно).
7. **Grafana provisioning.** Метрики: один датасорс «Prometheus» с env-интерполяцией
   URL (`url: $METRICS_DS_URL` → prometheus:9090 / victoriametrics:8428) — дашборды
   не меняются. Трейсы: два файла Jaeger/Tempo с разными uid — активен тот, чей
   движок поднялся; красный датасорс в UI нештатного профиля — норма.

## 8. Детальный план по профилям

Каждый профиль закрывается своим DoD (чеклист внизу раздела). Начальные лимиты
новых сервисов — щедрые; ужатие по фактическим `docker stats` — этап D4.

### 8.1 `full` — база регрессии (этап D0) — ВЫПОЛНЕН, smoke PASSED 2026-12-12

- Ничего не меняется в составе: kafka + jaeger + prometheus + redis.
- Попутно на D1: kafka/jaeger/prometheus/redis получают `profiles: [broker-kafka]`
  / `[obs-full]`, сервисы приложения — `restart: unless-stopped` (выравнивание
  с deploy.model.json), smoke-развязка (§7.4).
- Роль: baseline для сравнения RAM/p95 во всех замерах и «канонический» профиль
  для собеса (полный стек как в проде).

### 8.2 `lite` — этап D1 (ноль кода на Go) — ВЫПОЛНЕН, smoke PASSED 2026-12-12

**Новые сервисы compose:**

| Сервис | Образ (зафиксирован на D1) | Профиль | Лимит | Healthcheck | Порты host | Псевдоним |
|---|---|---|---|---|---|---|
| redpanda | docker.redpanda.com/redpandadata/redpanda:v24.2.7 | broker-redpanda | 384M | `rpk cluster health` | 9092 (тулинг) | `eventbus` |
| tempo | grafana/tempo:2.6.1 | obs-lite | 256M | http `/ready` :3200 | — | — |
| victoriametrics | victoriametrics/victoria-metrics:v1.158.0 (стабильная линия; имя с дефисом — не victoriametrics/victoriametrics) | obs-lite | 256M | http `/health` :8428 | 8428 (k6 rw) | — |
| valkey | valkey/valkey:8-alpine | obs-lite (заменяет redis) | 192M | `valkey-cli ping` | — | `redis` |

> Внимание: valkey заменяет redis (cart — единственный потребитель), поэтому
> находится в одном профиле-наборе с obs-lite: `.env.lite` =
> `COMPOSE_PROFILES=broker-redpanda,obs-lite`. Строгая взаимная исключённость
> пар redis/valkey и jaeger/prometheus/kafka/redpanda — проверяется ручным
> compose-up обоих env-файлов на D1.

**Конфиги:** `deploy/tempo/tempo.yaml` (OTLP grpc :4317 + http :4318, local disk
storage, retention 24h); VM флагами command (`-retentionPeriod` — у VM он в месяцах,
минимум 1 — диск маленький, честно фиксируем); env: `OTEL_EXPORTER_OTLP_ENDPOINT=
http://tempo:4317` (в full трейсинг сегодня опционален и выключен дефолтом — в lite
включаем осознанно), `METRICS_DS_URL=http://victoriametrics:8428`.

**Файлы D1:** deploy/docker-compose.yml · .env.example / .env.lite · Makefile
(`ENV?=`, `K6_PROMETHEUS_REMOTE_WRITE_URL` passthrough) · deploy/smoke.sh (§7.4)
· deploy/tempo/tempo.yaml · provisioning-файлы · deploy.model.json (+4 сервиса) →
`devst deploy canon` · фактические замеры → таблица §2.

**DoD D1:** build/vet/test/arch/check/deploy-check зелёные · smoke зелёный на full
и lite · Grafana: дашборд читает VM, трейсы видны через Tempo-datasource · k6
checkout.js шлёт remote-write в VM · `docker stats`-цифры lite в §2 · log-запись.

### 8.3 `nano` — этап D2 (адаптер NATS) — ВЫПОЛНЕН, smoke PASSED 2026-12-12

**Код (швы из §4.2):**

| Шаг | Файлы | Что |
|---|---|---|
| 1 | pkg/eventbus (или в pkg/kafka рядом) | интерфейсы `Publisher` / `ConsumerGroup` без типов движков |
| 2 | pkg/kafka | существующий Publisher/loop implements интерфейсов — поведение не меняется |
| 3 | pkg/nats | JetStream: publisher (Publish→JetStream publish, sync-ack) + consumer (durable, AckExplicit, AckWait, ручной ack после handler-ок) |
| 4 | services/checkout/…/outboxrelay, services/{notifications,analytics}/…/kafkaconsumer | поле → интерфейс; в cmd — выбор по `BROKER_TYPE` (`kafka` default / `nats`) |
| 5 | тесты | юнит-адаптеров (ack/нак/дедуп) + контрактный тест «publish N → consume N, дубль события дедупится» |

**Семантика (из §4.3):** дедуп `(order_id, event_type)` уже в контракте — не меняется.
Per-aggregate порядок: стартуем с одним subject `hm.orders.events` (порядок по key
ослаблен — осознанный trade-off); стратегия «subject per key» оценивается по итогам
smoke/замеров и фиксируется в log/ при закрытии D2.

**Compose:** nats:2.10-alpine `-js`, лимит 64M, healthcheck tcp :4222, порт host
4222, псевдоним `nats`; env `.env.nano` = `COMPOSE_PROFILES=broker-nats,obs-lite`,
`BROKER_TYPE=nats`, `NATS_URL=nats://nats:4222` (пустой NATS_URL → релей/консьюмеры
отключены — зеркалирует текущую graceful-деградацию по пустому KAFKA_BROKERS).
Stream ORDERS: retention Limits, окно дедупа JetStream — при реализации.

**DoD D2:** DoD-набор D1 для nano env · smoke зелёный на full/lite/nano ·
outbox-события дошли до notifications и analytics (проверка smoke) · юнит+
контрактные тесты зелёные · `devst arch check` 0 (pkg/nats разрешён матрицей) ·
log-запись с фиксацией стратегии порядка.

### 8.4 `edge` — этап D3 (эксперимент Nisshi) — ВЫПОЛНЕН, preliminary no-go (см. ниже)

**Compose:** образ ghcr.io/nisshi-io/nisshi — публикуется ТОЛЬКО :latest, релизных
тегов нет (зафиксировано как есть на D3, апнуть при появлении тега); слушатель Kafka
API :9092, env `STORAGE_ENGINE=postgres://…@postgres:5432/events`; лимит 256M,
healthcheck tcp :9092, псевдоним `eventbus`.
Состояние — в новом db `events` на общем Postgres: `deploy/postgres/init-many-dbs.sh`
+ строка в документе. env `.env.edge` = `COMPOSE_PROFILES=broker-nisshi,obs-lite`.
Внимание: на СУЩЕСТВУЮЩЕМ pgdata-объёме база `events` не создастся (init сработал
однажды) — один раз руками `CREATE DATABASE events` (комментарий в .env.edge).

**Протокол замеров (решает go/no-go):** `docker stats --no-stream` до/под нагрузкой ·
k6 checkout.js + spike на full и edge · сравнение p95/gRPC-ошибок · рост диска PG за
прогон. Пороги: p95 edge ≤ +20% от baseline full; без OOM-рестартов; рост PG-диска
в пределах объёма событий (числа фиксируются в §2). Не проходит порог → профиль
сносится, запись в decisions.md («эксперимент закрыт: причины»).

**DoD D3:** smoke на edge (events-check §7.4 работает против nisshi как kafka-api) ·
замеры по протоколу в §2 · вердикт владельца зафиксирован (оставляем/сносим) ·
log-запись.

### 8.5 `D4` — тюнинг (все профили)

- ~~storefront `output: "standalone"`~~ — уже было в репе (next.config.ts +
  Dockerfile копируют .next/standalone) — зафиксировано, чтобы не считалось долгом.
- Postgres: `shared_buffers` через env — сделано на D1 (`PG_SHARED_BUFFERS`:
  256M full, 128M lite/nano/edge).
- Ужатие лимитов Go-сервисов и новых движков по накопленным `docker stats`.
- disabledRules-гигиена: `port:conflict` отключён точечно в deploy.model.json
  (профильно-исключающие движки шарят host-порты by design); `route:orphan` у
  инфры остаётся честным warn.

### Общий DoD-чеклист любого профиля

`make build` · `make vet` · `make test` · `make arch` (0 нарушений) ·
`devst check` · `devst deploy check` · `make smoke` зелёный на проверяемом профиле
И на full · k6 checkout.js с remote-write в активный движок метрик · замеры в §2 ·
log-запись сессии.

## 9. Прецедент для резюме (формулировка)

«В проде подразумевается Apache Kafka; в деплое — 4 профиля: full (Kafka/Jaeger/
Prometheus), lite (Redpanda/Tempo/VictoriaMetrics — в 1.6 раза меньше RAM), nano (NATS
JetStream через ports & adapters, свой адаптер на nats.go) и edge (эксперимент: Nisshi,
Kafka API поверх Postgres). Состав 14 микросервисов (12 core + AI-ассистент), сага,
outbox, k6 — одинаковы во
всех профилях; переключение — env + compose profiles, границы — Clean Arch».
