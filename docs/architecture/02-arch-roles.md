<!-- GENERATED из arch.model.json (фича 16, ADR-030). НЕ ПРАВИТЬ РУКАМИ: правь модель, затем devst arch canon -->
# Архитектура: роли и границы

> **Статус:** генерируемая проекция arch.model.json (ручные правки детектятся) · **Обновлено:** 2026-12-02
> **Суть:** карта архитектурных ролей и разрешённых границ — правится через модель, не руками.

> defaultDeny: да (не разрешено явно — запрещено)
> **База:** extends clean (вшитый пресет-«фабрика»; отвязать — devst arch detach)

## Роли

| Роль | Пути | Флаги | Откуда (why) |
|---|---|---|---|
| entities *(унаследовано)* | src/entities/** | — | — |
| usecases *(унаследовано)* | src/usecases/** | — | — |
| adapters *(унаследовано)* | src/adapters/** | — | — |
| frameworks *(унаследовано)* | src/frameworks/** | — | — |
| domain | services/*/internal/domain/** | — | — |
| usecase | services/*/internal/usecase/** | — | — |
| adapter-primary | services/*/internal/adapter/primary/** | — | — |
| adapter-secondary | services/*/internal/adapter/secondary/** | — | — |
| composition-root | services/*/cmd/** | — | — |
| app-config | services/*/internal/config/** | — | — |
| pkg-obs | pkg/obs/** | — | — |
| pkg-kafka | pkg/kafka/** | — | — |
| pkg-postgres | pkg/postgres/** | — | — |
| pkg-server | pkg/server/** | — | — |
| pkg-config | pkg/config/** | — | — |
| api-contracts | api/gen/** | — | — |

## Границы (разрешённые импорты)

```mermaid
graph TD
  usecases --> entities
  adapters --> usecases
  adapters --> entities
  frameworks --> adapters
  frameworks --> usecases
  frameworks --> entities
  usecase --> domain
  usecase --> pkg_obs
  usecase --> api_contracts
  adapter_primary --> usecase
  adapter_primary --> domain
  adapter_primary --> api_contracts
  adapter_secondary --> usecase
  adapter_secondary --> domain
  adapter_secondary --> api_contracts
  adapter_secondary --> pkg_kafka
  adapter_secondary --> adapter_secondary
  composition_root --> domain
  composition_root --> usecase
  composition_root --> adapter_primary
  composition_root --> adapter_secondary
  composition_root --> app_config
  composition_root --> pkg_obs
  composition_root --> pkg_kafka
  composition_root --> pkg_postgres
  composition_root --> pkg_server
  composition_root --> pkg_config
  composition_root --> api_contracts
  app_config --> pkg_config
```

## Внешние пакеты

| Роль | Разрешено |
|---|---|
| adapter-primary | context, crypto, encoding, errors, fmt, github.com, google.golang.org, io, log, net, path, strconv, strings, testing, time, github.com/someguy3021/hypermarket-platform/services/*/internal/adapter/primary/** |
| adapter-secondary | context, crypto, database, embed, encoding, errors, fmt, github.com, go.opentelemetry.io, golang.org, google.golang.org, image, log, math, os, path, strconv, strings, sync, testing, time, github.com/someguy3021/hypermarket-platform/services/*/internal/adapter/secondary/** |
| app-config | github.com, strings, time, github.com/someguy3021/hypermarket-platform/services/*/internal/config/** |
| composition-root | context, github.com, go.opentelemetry.io, google.golang.org, log, os, syscall, time, github.com/someguy3021/hypermarket-platform/services/*/cmd/** |
| domain | errors, fmt, github.com, sort, strings, testing, time, unicode, github.com/someguy3021/hypermarket-platform/services/*/internal/domain/** |
| pkg-config | github.com, time, github.com/someguy3021/hypermarket-platform/pkg/config/** |
| pkg-kafka | context, fmt, github.com, time, github.com/someguy3021/hypermarket-platform/pkg/kafka/** |
| pkg-obs | context, go.opentelemetry.io, log, os, strings, github.com/someguy3021/hypermarket-platform/pkg/obs/** |
| pkg-postgres | context, errors, fmt, github.com, time, github.com/someguy3021/hypermarket-platform/pkg/postgres/** |
| pkg-server | context, errors, fmt, github.com, go.opentelemetry.io, google.golang.org, log, net, runtime, sync, time, github.com/someguy3021/hypermarket-platform/pkg/server/** |
| usecase | context, crypto, encoding, errors, fmt, github.com, go.opentelemetry.io, io, log, sort, sync, testing, time, github.com/someguy3021/hypermarket-platform/services/*/internal/usecase/** |

