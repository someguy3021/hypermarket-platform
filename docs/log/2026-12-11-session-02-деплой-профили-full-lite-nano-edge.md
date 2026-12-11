# Сессия 2 (2026-12-11): деплой-профили full/lite/nano/edge

> **Суть:** зафиксировано решение ADR — движки инфраструктуры (event-bus, tracing,
> metrics, cache) заменяемы по 4 compose-профилям; состав 12 сервисов/сага/outbox/k6
> не упрощается нигде. Документация готова, код не тронут.
> **Коммиты:** — (заполни в конце сессии).
> **Файлы:** docs/decisions.md, docs/architecture/04-deploy-profiles.md (новый),
> docs/open-questions.md, docs/README.md, перегенерированы 02/03-проекции.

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

## Что осталось / что всплыло

- Этап D1 (lite): compose-профили broker-redpanda + obs-lite, ноль кода, smoke на
  обоих профилях; обновить deploy.model.json + перегенерировать канон под профили.
- Этап D2 (nano): швы Publisher/Consumer на границе pkg→adapter (сейчас outboxrelay
  и kafkaconsumer держат конкретный *kafka.Publisher), pkg/nats + адаптеры,
  BROKER_TYPE в cmd/*.
- Этап D3 (edge): Nisshi-профиль + замеры k6/docker stats → go/no-go владельца.
- Этап D4 (тюнинг): storefront standalone, shared_buffers через env, ужатие лимитов.
- Предупреждение devst check «стандарт-устарел» (репа на v1.22, CLI знает v1.24) —
  сверка с changelog стандарта, отдельная задача владельца/агента.

## Гейт закрытия сессии (фича 04 §7)

- Затронутые задачи сведены: «задач нет» — devst board
- Хвосты: этапы D1–D4 — план в 04-deploy-profiles.md §7, в реестр задач при старте D1
- Свип: чужих док нет (соседние репы отсутствуют).

## Итог

- Состояние: код не менялся; devst check / arch check / deploy check — прогнаны,
  канон-дрейф проекций 02/03 перегенерирован; границы Clean Arch — 0 нарушений.
