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

