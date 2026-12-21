# Hypermarket Platform — Документация

> **Статус:** живая карта · **Обновлено:** 2026-12-20 · **Тир:** T1 (dev-standard v1.22)
> **Суть:** карта документации. L0-файл: агент читает всегда, первым после AGENTS.md.
> **Связанное:** [../AGENTS.md](../AGENTS.md)

Event-driven маркетплейс «свой Ozon»: 14 Go-микросервисов (12 core + inference/assistant
— AI-этап; gRPC `hm.*`, Kafka, сага
checkout с компенсациями, outbox), витрина Next.js, k3d-профили, обсервабилити
(Prometheus/Grafana/Jaeger), нагрузка k6. Монорепа: Go workspace — модуль на сервис.
Образовательный клон, вдохновлён публичными материалами Ozon Tech.

<!-- devst:now -->
## Сейчас

- Фаза: perf-слой «продвинутый инженерный уровень» M0–M5 [ГОТОВА] —
  [perf-layer-grand-plan.md](./roadmap/perf-layer-grand-plan.md) исполнен за
  гига-сессию (сессия 10): L1/L2 кэш catalog + event-driven инвалидация,
  nginx edge единым фронтом, next/image AVIF/WebP, sticky LB — всё A/B-замерено
  (0 ошибок нагрузки, p95 6.65→3.71мс, PG ~2000→~4 qps) и chaos-верифицировано
  (kill приклеенной реплики — 0 клиентских ошибок); фичи universe 14.4/14.8 ✅
- Последняя сессия: 11 (2026-12-21) — дожим покрытия после perf-слоя:
  честный WSL-замер с integration-профилями, **ядро 42.0 → 62.1% — цель
  «≥60% ядра» достигнута** (secondary 16.4→59.5 ✅, pkg 36.4→56.4, primary
  55.8→60.9); pkg-дожим (kafka roundtrip через новый HOST-listener,
  postgres, config, metrics), media полностью, admin grpcapi bufconn,
  secondary-свит нулей (9 свитов в раннере); **найден и починен реальный
  баг пагинации notifications** (курсор по lookahead-строке терял запись
  на границе страниц) —
  [log/2026-12-21-session-11-покрытие-дожим-pkg-media-admin.md](./log/2026-12-21-session-11-покрытие-дожим-pkg-media-admin.md)
- Горячее: [test-coverage-grand-plan](./roadmap/test-coverage-grand-plan.md) —
  гига-план: ядро ≥60% ✅, secondary ≥55% ✅; хвосты: pkg server.Run
  lifecycle, primary auth grpcapi + seller.go, usecase/domain дожимы;
  следующий этап —
  [phase-1-ai-ассистент-план-работ.md](./roadmap/phase-1-ai-ассистент-план-работ.md)

## Карта документации

- [decisions.md](./decisions.md) — все мини-ADR одним файлом, сверху новые
- [architecture/arch.model.json](./architecture/arch.model.json) — канон границ Clean
  Arch (роли, default-deny матрица рёбер)
- [architecture/02-arch-roles.md](./architecture/02-arch-roles.md) — генерируемая
  проекция модели (не править руками)
- [architecture/deploy.model.json](./architecture/deploy.model.json) — топология
  деплоя: сервисы, порты, зависимости, ресурсы
- [architecture/03-deploy-topology.md](./architecture/03-deploy-topology.md) —
  генерируемая проекция топологии (не править руками)
- [architecture/04-deploy-profiles.md](./architecture/04-deploy-profiles.md) —
  деплой-профили full/lite/nano/edge: сменные движки по ролям, швы Clean Arch,
  RAM-бюджет (ADR от 2026-12-11)
- [architecture/05-ai-ассистент-чат-консультант-на-витрине.md](./architecture/05-ai-ассистент-чат-консультант-на-витрине.md) —
  дизайн AI-ассистента: тиры T0/T1/T2, двойная реализация (Go/Eino + Python/LangGraph),
  inference-гейтвей, атрибутная модель Ozon-стиля (ADR от 2026-12-15)
- [roadmap/phase-1-ai-ассистент-план-работ.md](./roadmap/phase-1-ai-ассистент-план-работ.md) —
  полный план работ: этапы 0–5 (Ф1), 6 (Ф2), 7 (Ф3-опции), контракты, риски, гейты
- [roadmap/ozon-feature-universe.md](./roadmap/ozon-feature-universe.md) —
  полный каталог фич Ozon-класса (206 позиций по 18 доменам) со статусом каждой
  в нашем пете (✅/🟡/❌) — источник для плана
- [roadmap/seller-feature-universe.md](./roadmap/seller-feature-universe.md) —
  каталог фич платформы продавца Ozon-класса (126 позиций по 10 доменам),
  статусы пета (✅1/🟡8/❌117)
- [roadmap/seller-grand-plan.md](./roadmap/seller-grand-plan.md) —
  гига-план «Платформа продавца»: арх-решения (merchant-сущность, снапшот
  продавца в заказе, роль seller), фазы S1–S7 с гейтами
- [roadmap/vitrina-grand-plan.md](./roadmap/vitrina-grand-plan.md) —
  гига-план витрины: диагноз, критерий «сеньор рядом», фазы A–H с гейтами,
  принципы (MUI-first, dark-from-day-one), чек-лист фазы A
- [roadmap/perf-layer-grand-plan.md](./roadmap/perf-layer-grand-plan.md) —
  гига-план «Perf-слой» (продвинутый инженерный уровень): edge/CDN, LB + sticky,
  L1 in-proc / L2 Redis кэш с event-driven инвалидацией, cache-stampede-эксперимент
  на k6, милями M0–M5 (принят автором, протокол решений внутри; исполнение)
- [open-questions.md](./open-questions.md) — открытые вопросы и долги

### `log/` — рабочий журнал по сессиям

- Последние: [2026-12-21-session-11-покрытие-дожим-pkg-media-admin.md](./log/2026-12-21-session-11-покрытие-дожим-pkg-media-admin.md) · [2026-12-21-session-10-perf-слой-advanced-engineering.md](./log/2026-12-21-session-10-perf-слой-advanced-engineering.md) · [2026-12-18-session-09-платформа-продавца-S1-S7.md](./log/2026-12-18-session-09-платформа-продавца-S1-S7.md).
  Всего: 11 (старые — сортировкой имён файлов).

## Как искать

1. Тема → карта → нужный файл.
2. Символ/файл кода → grep по имени в docs/.
3. Границы слоя → arch.model.json; живая проверка — `make arch`.

## Соглашения

- Решения: Контекст → Опции → Решение → Последствия; тупики — в Опциях.
- Вырос до полноценных ADR/roadmap — `devst init t2` поверх (структура добавляется,
  не переделывается).
- Границы Clean Arch менять только через arch.model.json + `devst arch canon`,
  затем `make arch` до коммита.
