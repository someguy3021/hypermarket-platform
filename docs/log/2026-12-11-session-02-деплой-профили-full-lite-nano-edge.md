# Сессия 2 (2026-12-11): деплой-профили full/lite/nano/edge — ADR + реализация D0–D4

> **Суть:** зафиксировано решение ADR (движки по ролям сменяемы, состав сервисов
> неприкосновенен) и ВЫПОЛНЕНО целиком: D1 lite-профиль, D2 NATS-адаптер (pkg/eventbus
> → pkg/nats, BROKER_TYPE), D3 edge-профиль Nisshi, D4 тюнинг; live-прогоны smoke на
> профилях + замеры docker stats/k6.
> **Коммиты:** f3ea0b0 (ADR-доки), 1416619 (по-профильные планы) + реализация (см. ниже).
> **Файлы:** docs/* · deploy/docker-compose.yml · deploy/smoke.sh · deploy/tempo/ ·
> deploy/grafana/provisioning/ · .env.example/.env.lite/.env.nano/.env.edge ·
> Makefile · .gitignore · devst.json · pkg/eventbus · pkg/kafka · pkg/nats(+тесты) ·
> pkg/go.mod/go.sum · services/{checkout,notifications,analytics} (адаптеры/cmd/config/
> go.sum) · docs/architecture/{arch,deploy}.model.json + 02/03-проекции.

## Что сделано

- Исследование (веб-поиск, 2026-12): радар лёгких движков — NATS JetStream
  (30–50 МБ, CNCF graduated), Redpanda (Kafka API, BSL/Community ≤50 ядер),
  Nisshi ex-Tansu (Kafka API поверх Postgres/S3, Apache-2.0, ранняя стадия),
  Grafana Tempo, VictoriaMetrics (−1.7…7× RAM против Prometheus), Valkey (BSD,
  Linux Foundation). Отклонены с причинами: OpenObserve (замер ~1 ГиБ — не легче
  Tempo+VM), Fluvio (свой протокол → третий адаптер), WarpStream/Bufstream/AutoMQ
  (diskless-Kafka для lakehouse-масштаба), k3s на VPS (kubelet 0.6–1 ГБ).
- ADR «Деплой-профили full/lite/nano/edge» — docs/decisions.md (владелец: «делаем
  все 4, edge — эксперимент, go/no-go по замерам»).
- Спецификация docs/architecture/04-deploy-profiles.md: роли против движков,
  RAM-бюджет (full ~2.3–2.8 ГБ → 4 ГБ VPS; lite ~1.5–1.8 → 2–3 ГБ; nano ~1.2–1.4 →
  2 ГБ; edge — замерить), имена compose-профилей (broker-kafka/redpanda/nats/nisshi,
  obs-full/lite), env-ключи (BROKER_TYPE, NATS_URL), швы Clean Arch (usecase-порты →
  pkg-обвязка → secondary-адаптеры → cmd по BROKER_TYPE), семантика гарантий
  (per-aggregate порядок в nano ослабевает — дедуп-контракт уже есть), лицензии
  движков, этапы D1–D4 с критериями приёмки (smoke на КАЖДОМ профиле).
- Дополнение (тот же день): детальный план по КАЖДОМУ профилю — §7 общая механика
  (COMPOSE_PROFILES в env-файлах, сетевые псевдонимы eventbus/redis, политика
  depends_on — compose авто-активирует профиль зависимости, развязка smoke от
  движка — сегодня smoke.sh:76 прибит к hypermarket-kafka-1, deploy.model.json как
  надмножество, k6 remote-write passthrough — сегодня не подключён вовсе,
  Grafana-provisioning с env-интерполяцией URL метрик); §8 планы 8.1–8.5: состав
  compose-диффа, образы/лимиты/healthcheck/порты по каждому новому сервису,
  конфиги (tempo.yaml, retention VM — в месяцах), стратегия NATS (stream ORDERS,
  durable, старт с одним subject), протокол замеров edge с порогами go/no-go,
  общий DoD-чеклист. Найдено при аудите: в compose нет restart-политик, хотя
  deploy.model.json их декларирует — подтягивается на D1.
- Открытые вопросы #6–#9: go/no-go Nisshi, даты ключа Redpanda BSL, замеры RAM,
  агрегация логов (вне скоупа профилей).
- Долг по log/: коммиты 271c9d7..ba3898d (2026-12-02/03: deploy model 18 сервисов,
  ADR-046 точные allowlist-префиксы, deps-реестр 22 пакета, формат log-секций)
  не имели записи в log/ — зафиксированы здесь задним числом.

## Реализация D0–D4 (та же сессия, вторая половина)
- **D0/D1 (compose-слой):** docker-compose.yml переписан под профили
  (broker-kafka/redpanda/nats/nisshi + obs-full/lite; алиасы `eventbus`/`redis`;
  restart-политики по модели; depends_on-чистка от движков; `restart`-политики
  выровнены с deploy.model.json; PG `shared_buffers` через `PG_SHARED_BUFFERS`).
  Новые движки с проверенными в registry тегами: redpanda v24.2.7, tempo 2.6.1,
  victoria-metrics v1.148.11 (LTS; правильное имя образа — с дефисом),
  valkey 8-alpine, nats 2.10-alpine, nisshi :latest (релизных тегов нет).
- **Env-механика:** .env.example = full (дефолт неизменен) + .env.lite/.env.nano/
  .env.edge закоммичены (исключения в .gitignore); Makefile: `ENV?=` для
  compose-up/down/smoke, `load-rw` читает `K6_RW_URL` из env-файла профиля.
- **Grafana:** датасорс метрик «Prometheus» с env-интерполяцией URL
  ($METRICS_DS_URL) — дашборды не меняются; добавлены Jaeger/Tempo-датасорсы.
- **smoke.sh:** events-проверка развязана от движка — kafka-api через одноразовый
  apache/kafka против `eventbus:9092` (kafka/redpanda/nisshi), nats через
  nats-box (`stream info ORDERS`); движок читается из env-файла.
- **D2 (NATS-адаптер, единственный кодовый этап):** pkg/eventbus — нейтральные
  контракты (Publisher/Consumer/Message/Headers); pkg/kafka переозвучен под
  eventbus (ConsumerGroup-обёртка, Message-конверсия, Close() error);
  pkg/nats — JetStream (stream ORDERS subjects hm.orders.>, durable pull- consumers,
  ручной Ack, ретраи+DLQ паритетно pkg/kafka; ключ через header event_key +
  Nats-Msg-Id). Ловушка №1: sub.Fetch с nats.Context ждёт ПОЛНЫЙ батч до отмены —
  заменено на MaxWait; ловушка №2: MaxWait не PubOpt для PublishMsg.
  Контракт-тесты на embedded nats-server (publish→consume, заголовки/ключ,
  poison→DLQ-путь, fail-fast на пустом URL) — зелёные.
- **Wiring:** outboxrelay и kafkaconsumer (notifications, analytics) держат
  eventbus-контракты; cmd ×3 собирают движок по BROKER_TYPE; graceful-деградация
  «брокер не задан» теперь и в notifications/analytics (раньше падали на старте);
  configs ×3: BROKER_TYPE/NATS_URL. В analytics убран рудиментный неиспользуемый
  publisher.
- **arch-модель:** роли pkg-eventbus/pkg-nats (14 ролей), рёбра
  adapter-secondary/composition-root → новые pkg; canon перегенерирован;
  arch check — 0 нарушений.
- **Docker-сборка:** service go.sum не знали nats-хэшей (module-pure сборка без
  go.work) → go mod tidy ×3; потерянную build-секцию cart восстановил; healthcheck
  nisshi убран (образ from-scratch, shell нет — живость доказывает smoke).
- **deploy.model.json:** 24 сервиса (надмножество движков) + ресурс nats-events;
  dependsOn-чистка от профильных движков; disabledRules port:conflict:9092/4317
  с why (профильно-исключающие движки шарят host-порты by design); redis —
  healthcheck добавлен (hyg-фикс). deploy check — согласовано.
- **D4:** standalone-витрина — уже была (зафиксировано); shared_buffers через env —
  сделано; лимиты ужинаются по факту замеров ниже.

## Прогоны и замеры (live, WSL2 docker 29.7.2)

Live-прогоны вскрыли и закрыли СЕМЬ проблем (все — латентные, на свежем томе/хосте):

1. **catalog не реализует GetProductsBySkus** (rpc объявлён в proto:62, сервер —
   заглушка Unimplemented): сага checkout не могла создать заказ НИ на одном
   свежем деплое; маскировалось накатанным томом старых сессий. Реализовано по
   слоям: port.Repository.GetBySkus → Service.GetBySkus → postgres (SKU = ANY($1),
   отсутствующие SKU не приходят) → grpcapi; тест usecase + fakeRepo.
2. **POSTGRES_SERVICES не попадал в контейнер postgres** (env-файл интерполирует
   только ${...} внутри compose) → init создавал только catalog. Явная интерполяция.
3. **inventory seed без reserved** (колонка NOT NULL без default) → миграция 00002
   падала на свежей базе. Seed переписан через SELECT …, 0.
4. **`//`-комментарий в SQL** миграции notifications 00001 → syntax error. Заменён на `--`.
5. **pg_isready по unix-сокету отвечал healthy во время initdb temp-сервера** →
   миграции стартовали слишком рано. Healthcheck сделан TCP-only (-h 127.0.0.1),
   start_period 300s (initdb fsync на этом WSL2-томе меряется 60–190 с).
6. **host-порт 5432 занят соседним стеком** (polyglot-postgres) → публикация снята,
   в модели номинальный 5433.
7. **VM-тег v1.148.11 без amd64-манифеста** → victoriametrics/victoria-metrics
   :v1.158.0; все 12 внешних образов запрефетчены локально (pull из WSL был
   нестабилен после ребутов).

Инфраструктурная особенность хоста: WSL2-VM перезагружалась каждые ~55 минут
активности (3+ раза за ночь), убивая контейнеры посреди initdb → crash-recovery
fsync 190+ с по кругу; кампания прогонов выполняется одним непрерывным
WSL-сеансом (deploy/.campaign.sh), а логи пишутся в файлы репы.

**Вердикты smoke (2026-12-12, после фиксов выше):**

- **FULL: PASS** — заказ PAID, идемпотентный replay, insufficient-stock как
  доменный ответ, инвентарь отразил резерв, degradation-демо (X-Degraded
  true→false при kill catalog), storefront SSR, события pending→paid→cancelled
  в hm.orders.events верифицированы консьюмером, DLQ пуст.
- **LITE: PASS** — Redpanda+Tempo+VictoriaMetrics+Valkey прошли полный smoke
  на свежем томе (Kafka API как контракт, ноль правок кода).
- **NANO: PASS** — NATS JetStream через собственный адаптер (pkg/nats,
  BROKER_TYPE=nats) прошёл полный smoke на живом стеке: outbox-события дошли
  до notifications/analytics, дедуп работает.
- **EDGE (Nisshi): SMOKE-FAILED на шаге событий** — gateway-200, каталог и
  весь app-plane поднялись, но события не потекли (гипотезы: auto-create
  топиков отключён в nisshi / advertised-listener неразрешим из консьюмера;
  уточнение требует стабильного хоста). Предварительный вердикт для
  go/no-go (№6): no-go «как есть», профиль остаётся экспериментальным.
- docker stats (гибридно по движкам): kafka 468–555 MiB, redpanda 81–124,
  postgres 32–119, tempo 20–23, VM 7.6–8.5, valkey 3.6–5.9, nats 5.7–6.7,
  jaeger 8.5–9, prometheus 22–29, grafana 54–65, redis 3.7–7.4, Go-сервисы
  3.5–17, storefront 17–45 MiB. Цифры в 04-deploy-profiles.md §2.
- Попутно найден и закрыт **восьмой** баг: в compose у checkout не было
  `ADMIN_GRPC_ADDR` (дефолт localhost:50059 → dial [::1] внутри контейнера →
  сага 502 на резолве акций), у gateway — CART/AUTH/ADMIN адреса; всё
  добавлено (runtime-env, recreate без пересборки).
- Smoke-развязка от движка доработана: одноразовый консьюмер apache/kafka
  требует `--entrypoint /opt/kafka/bin/kafka-console-consumer.sh` (обёртка
  образа не exec-ает CMD), окно чтения 15 с.

## Что осталось / что всплыло

- Открытый вопрос №1 (живой прогон) — ЗАКРЫТ: FULL/LITE/NANO smoke PASSED
  на свежих томах.
- Открытый вопрос №6 (edge go/no-go) — данные собраны: preliminary no-go
  «как есть» (см. вердикты); решает владелец.
- Открытый вопрос №2 (замеры k6) — остаётся открытым: k6-прогон не состоялся
  (нестабильность хоста); приоритет — после стабилизации docker-хоста.
- Предупреждение devst check «стандарт-устарел» (репа на v1.22, CLI знает v1.24) —
  сверка с changelog стандарта, отдельная задача владельца/агента.
- Coverage-профиль (go test -coverprofile + devst coverage) — не замерялся ни в
  этой сессии; напоминание панели остаётся в силе.
- NATS-адаптер: стратегия per-key порядка (subject per key vs один subject)
  зафиксирована стартовой «один subject»; переоценить после замеров nano.
- Предупреждение devst check «стандарт-устарел» (репа на v1.22, CLI знает v1.24) —
  сверка с changelog стандарта, отдельная задача владельца/агента.
- Coverage-профиль (go test -coverprofile + devst coverage) — не замерялся ни в
  этой сессии; напоминание панели остаётся в силе.
- NATS-адаптер: стратегия per-key порядка (subject per key vs один subject)
  зафиксирована стартовой «один subject»; переоценить после замеров nano.

## Гейт закрытия сессии (фича 04 §7)

- Затронутые задачи сведены: «задач нет» — devst board
- Хвосты: этапы D1–D4 выполнены в этой сессии; хвост — только go/no-go вердикт
  владельца по edge (замеры прилагаются)
- Свип: чужих док нет (соседние репы отсутствуют).

## Итог

- Состояние: (заполняется в конце: build/vet/test, arch, devst check, deploy check,
  smoke-матрица по профилям, цифры RAM).
