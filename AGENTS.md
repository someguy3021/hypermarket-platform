# AGENTS.md — Hypermarket Platform

> **Суть:** точка входа для ИИ-агентов. L0-файл: читать целиком перед любой работой.
> **Связанное:** [docs/README.md](./docs/README.md) — карта и панель «Сейчас»

Event-driven marketplace: Go-микросервисы (gRPC, Kafka, saga/outbox), Kubernetes, полная
обсервабилити; витрина на Next.js. Монорепа: Go workspace (`go.work`) — модуль на сервис;
границы сервисов = границы go-модулей (компилятор запрещает импорт internal/ соседа).
Тир: T1 (dev-standard). Образовательный клон, вдохновлён публичными материалами Ozon Tech.

## Архитектура (Clean Arch — канон границ)

Канон: `docs/architecture/arch.model.json` (презет clean + надстройка под монорепу).
Проверка: `devst arch check`. Правило зависимостей, кратко:

- `internal/domain/**` — импортирует ТОЛЬКО стандартную библиотеку Go.
- `internal/usecase/**` — импортирует domain + api/gen + `pkg/obs` (спаны). НИКОГДА
  не импортирует adapters, pkg/postgres, pkg/server, pkg/kafka, pkg/config.
- `internal/adapter/primary/**` (grpcapi, httpapi, webhooks) — импортирует usecase +
  domain + api/gen + pkg.
- `internal/adapter/secondary/**` (postgres, grpc-клиенты, redis, kafka, gateway-fake) —
  импортирует usecase (порты) + domain + pkg. Порты объявлены в usecase, адаптеры
  реализуют их (структурная типизация, без импорта primary).
- `cmd/**` — composition root: собирает всё, импортирует слои только СВОЕГО сервиса.
- Чужой `internal/` — запрещён всегда (и компилятором go-модулей тоже).
- `pkg/**` — общий код без доменных знаний сервисов; `internal/domain/**` не импортирует pkg.
- `storefront/**` — вне Go-архитектуры: Next.js + TS, лейаут Feature-Sliced Design
  (`src/app` — роутинг, `widgets/features/entities/shared` — слайсы с public-api через
  index.ts). Границы — та же arch-модель (composed: storefront=fsd), `devst arch check`
  енфорсит. Линт — oxlint (`pnpm lint`), пакет-менеджер — только pnpm.

## Окружение (проверка перед работой)

| Что | Команда |
|---|---|
| Сборка | `make build` (16 go-модулей = 14 сервисов [12 core + inference/assistant AI-этапа] + api + pkg) |
| Линт | `make vet` · витрина: `cd storefront && pnpm lint` (oxlint) |
| Юнит-тесты | `make test` |
| Интеграционные (нужен живой PG) | `TEST_PG_DSN=… go test ./internal/adapter/secondary/postgres/ -run TestIntegration` (inventory; catalog — гибридный поиск; checkout — orders/outbox, накатывают миграции сами) |
| Покрытие | `make coverage` (per-module `go test -coverprofile` + merge → `coverage.out` → `devst coverage`; зоны — devst.json) · профили интеграционных прогонов сливается из `deploy/covtmp/` |
| Интеграционные (пакетный раннер) | `deploy/integration-tests.sh` — catalog/checkout/inventory против одноразовых БД (ct/co/inv_test) на сети compose, миграции сами; профили в `deploy/covtmp/` |
| E2E (Playwright) | `cd storefront && pnpm e2e` — 34 спека против живого стека (serial: workers=1 — тесты мутируют общие демо-данные); браузеры: `npx playwright install` |
| Юнит-тесты витрины | `cd storefront && pnpm test` — vitest+jsdom на FSD-слайсы (money/slug/session, seller api); coverage json-summary для `devst coverage` |
| Зависимости | `devst deps check` (реестр: docs/dependencies.md, «Зачем» обязателен) |
| Proto | `make proto` (buf lint + generate; плагины в `~/go/bin`) |
| Локальный стек | `make stack-up [ENV=.env] [BUILD=1]` — устойчивый подъём: ждёт docker → compose up → ждёт postgres healthy (безопасен на холодной VM и после некрасивого килла) · `make stack-stop` — graceful stop перед выключением VM · `make compose-up [ENV=.env.lite\|nano\|edge]` / `make compose-down` — сырой compose (build/пересоздать/снести; профили — docs/architecture/04-deploy-profiles.md) |
| Смоук | `make smoke` (deploy/smoke.sh) |
| Нагрузка | `make load SCENARIO=checkout.js|assistant.js` / `make load-rw` (k6 в docker → Prometheus) |
| Arch-границы | `devst arch check` (канон: docs/architecture/arch.model.json; [edge]-нарушения ловятся) |

Особенности: Windows-хост, Docker живёт в WSL2 (Ubuntu-24.04); `.env` из `.env.example`
перед compose. Go 1.27 (`C:/Users/1/sdk/go/bin`), buf/protoc-плагины в `C:/Users/1/go/bin`.
Порты: gRPC 50051–50060, gateway REST :8090 (прямые входы k6/скриптов), витрина :3000 —
**через nginx-edge** (`deploy/nginx/edge.conf`, `deploy/` compose-сервис `edge`; кэш
медиа/статики, sticky; gateway и :8090 не трогать), Jaeger :16686, Grafana :3001,
Prometheus :9091. Деньги — только minor units. Миграции — goose, один файл с секциями
Up/Down, запуск отдельным one-shot шагом (`<svc> migrate up`), не на старте сервера.
Perf-слой (ADR 2026-12-21): кэш catalog включается/выключается env
(`CATALOG_CACHE_L1=false` — A/B-прогоны), L2 — `CATALOG_REDIS_ADDR`, события
`hm.catalog.events` — `KAFKA_BROKERS`; правка edge-конфига — `nginx -s reload`
(bind-mount compose'ом не пересоздаётся).

Жизненный цикл VM: `.wslconfig` держит `vmIdleTimeout=-1` — без него WSL-VM гаснет по idle
и некрасиво убивает стек (postgres уходит в WAL-восстановление на минуты, PG-зависимые
сервисы крешатся в цикле, а на Windows остаются висеть ложные wslrelay-порты). Перед
`wsl --shutdown`/выключением Windows — `make stack-stop` (graceful checkpoint PG).

_Проверено: 2026-12-21 (perf-слой M0–M5: edge :3000, кэш-флаги catalog, make-эквиваленты прогнаны вручную — make в PATH нет, таргеты копипастой из шапки Makefile)_

_Таблица — канон: любой тест/скрипт проверки, существующий в репе, обязан быть здесь.
Нашёл скрипт, которого нет в таблице, — это док-долг: внеси._

## devst CLI (репа ведётся по dev-standard)

Ритуалы (линт доков, arch, доска) — CLI devst. Команда `devst` может быть недоступна
в PATH — используй путь установки:

- CLI: `D:/()Store/_tools/devst/devst.exe`

Типовые вызовы: `… check` — линт конвенций · `… arch check` — границы · `… map` — карта.

## Соседние репозитории

| Репо | Роль в окружении | Наша? | Менять можно? |
|---|---|---|---|
| — | публичных соседей нет; blueprint проекта живёт вне репы (личный vault владельца) | — | — |

## Уровни чтения

- **L0 (всегда):** этот файл + [docs/README.md](./docs/README.md).
- **L1 (при взятии задачи):** шапки релевантных доков + карта.
- **L2 (по необходимости):** тела доков, решения.

## Правила

- Коммиты: английский, conventional commits, в `main` (соло-этап).
- Публичная гигиена: в коде/коммитах/README ноль ссылок на личный vault владельца.
- Языки: код и комментарии — английский; витринные тексты и dev-доки (docs/) — русский.
- Архитектурное изменение → ADR (docs/decisions.md / `devst new adr`) в момент решения.
- Границы Clean Arch менять только через arch-модель (см. выше), не наугад в коде.
- Go-импорты в go.work-лейауте резолвятся devst-графом (фикс владельца 2026-12-03,
  проверено пробником): `devst arch check` ловит [edge]-нарушения границ — держим
  их нулевыми всегда.
- Ссылки на код в доках — от корня репы, имена символов.

## После работы (Definition of Done)

- [ ] Тесты из таблицы «Окружение» прогнаны и зелёные.
- [ ] `devst arch check` — новых нарушений границ нет.
- [ ] Запись в docs/decisions.md — при архитектурном изменении.
- [ ] Панель «Сейчас» в docs/README.md обновлена.
