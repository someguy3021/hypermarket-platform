# Roadmap — Фаза 1: AI-ассистент: план работ

> **Статус:** Ф1+Ф2+Ф3 РЕАЛИЗОВАНЫ (бенчмарк-цифры и evals-прогон — при живом стеке) · **Обновлено:** 2026-12-15
> **Суть:** полный план реализации AI-ассистента: этапы 0–5 (Ф1 — ядро), этап 6 (Ф2 —
> py-реализация, T2, evals), этап 7 (Ф3 — опции). Контракты фиксируются заранее, этапы
> зависимостями: E0 → (E1 ∥ E2) → E3 → E4 → E5 → E6 → E7.
> **Связанное:** [architecture/05-ai-ассистент-чат-консультант-на-витрине.md](../architecture/05-ai-ассистент-чат-консультант-на-витрине.md) (дизайн),
> [decisions.md](../decisions.md) (ADR 2026-12-15, 2026-12-15 (б)), [open-questions.md](../open-questions.md) (#10, #13, #14)

**Цель:** чат-консультант на витрине (T0/T1) поверх self-hosted инференса с гибридным
поиском по атрибутному каталогу; в Ф2 — T2-агент и вторая (py) реализация мозга.

Границы фазы (Ф1 = этапы 0–5, Ф2 = этап 6, Ф3 = этап 7):
- В Ф1: атрибутная модель + SearchProducts (гибрид), services/inference, контракт
  hm.assistant.v1, Go/Eino реализация T0/T1 (Dory1.0-4B), gateway SSE, виджет,
  профили+smoke.
- НЕ в Ф1: T2-агентный цикл, py-реализация, reranker, guard-модель, cart-действия,
  MCP (см. НЕ-цели).

## Контракты и швы (фиксируются в E0, дальше не меняются без ADR)

- **Proto** `api/proto/hm/assistant/v1/assistant.proto`:
  `service AssistantService { rpc Chat(ChatRequest) returns (stream ChatEvent); }`;
  `ChatRequest { session_id, message, tier: TIER_AUTO|TIER_FAST|TIER_STANDARD|TIER_SMART }`;
  `ChatEvent { oneof: TextDelta | ToolStarted | ToolFinished | ProductCards |
  TierNotice | Done(usage) | Error }` — однонаправленный стрим.
- **Proto catalog** (`api/proto/hm/catalog/v1/catalog.proto`, расширение, backward-compatible):
  `Product.attributes map<string, AttributeValue>`; новые RPC `ListCategories()` (дерево)
  и `SearchProducts(SearchProductsRequest)` — `query, category_id, filters (валидация
  по attribute_defs), price range, sort, cursor` → `{products, facets, total, next_cursor}`.
- **Порты:** assistant gRPC **50061**, inference HTTP **8091** (вне занятых 50051–50060,
  8090, 3000, 3001, 9091).
- **Швы конфигов (env):**
  - catalog: `CATALOG_EMBEDDINGS_URL` (inference `/v1/embeddings`); unset → lexical-only
    (честная деградация).
  - inference: алиасы `hm.t1|hm.t2|hm.embed|hm.judge` → upstream `{base_url, model,
    api_key_ref?, budget_tokens, timeout, fallback}`; дефолт self-hosted:
    `HM_T1_URL` (llama.cpp, Dory GGUF), `HM_T2_URL` (vLLM, Qwen4-35B-A3B),
    `HM_EMBED_URL` (llama.cpp, harrier GGUF); API-провайдеры — опциональный fallback.
  - assistant: `ASSISTANT_INFERENCE_URL`, `ASSISTANT_CATALOG_ADDR`, `ASSISTANT_INVENTORY_ADDR`.
  - gateway: `GATEWAY_ASSISTANT_ADDR`, rate-limit per session (in-memory token bucket).
- **Гейт model swap:** hm.t1 не проходит evals или structured output не работает в
  PR-сборках llama.cpp (OQ #14) → алиас переопределяется на Qwen3.5-9B GGUF конфигом.

## Этапы

### 0.1 — Контракты и реестр зависимостей

- [x] `api/proto/hm/assistant/v1/assistant.proto` — новый пакет, `make proto` (buf lint + generate).
- [x] `api/proto/hm/catalog/v1/catalog.proto` — расширение: `attributes`, `ListCategories`,
      `SearchProducts` (+ `hm/catalog/v1/search.proto` если удобнее), реген.
- [x] `docs/dependencies.md`: записи eino (+eino-ext clients по факту импорта) — «Зачем».
- [x] `docs/architecture/deploy.model.json`: + assistant (gRPC 50061), + inference (HTTP 8091);
      `devst deploy check` зелёный (расхождения compose — после E5.1).
- **Проверка:** `make build` (все модули, включая реген api), `make arch`, `devst check`.

### 1.1 — Catalog: атрибутная модель + гибридный поиск (самый крупный бэкенд-кусок)

- [x] Миграция `services/catalog/internal/adapter/secondary/postgres/migrations/00003_attributes_search.sql`
      (goose, Up/Down): `categories` (id, parent_id, slug, title), `attribute_defs`
      (id, category_id → наследование по дереву, key, title, type string|number|enum|bool,
      unit, required, filterable), `product_attributes` (product_id, attribute_def_id,
      value_*; unique(product_id, attribute_def_id)), `products.search_tsvector`
      (генерируемая колонка title+brand+description, GIN) + pg_trgm GIN индекс,
      `products.embedding vector(1024)` (HNSW, nullable — null = lexical-only).
      Проверить наличие расширений pgvector/pg_trgm в compose-образе PG 17.
- [x] Миграция-сид `00004_attributes_seed.sql`: дерево категорий по существующему
      ассортименту + «Коврики для ванной» (демо-сценарий) + «Комплектующие ПК»
      (Процессоры, Видеокарты, Материнские платы, RAM, БП, SSD, Корпуса) с шаблонами
      атрибутов (socket, chipset, tdp_w, ram_type, psu_w, form_factor, …) и значениями
      на существующие товары; ~50 сид-компонентов ПК (подложка под validate_pc_build Ф2).
- [x] Domain: `category`, `attributedef`, расширение aggregate `product` (атрибуты).
- [x] Usecase: `GetCategoryTree`, `SearchProducts` (порт ретрива в secondary), порты
      `Embedder` (secondary). Фильтры — whitelist по `attribute_defs`, никакой
      конкатенации строк SQL.
- [x] Secondary postgres: рекурсивный CTE дерева; билдер фасетных фильтров (типизированный);
      lexical — `websearch_to_tsquery` + ts_rank, trgm-fallback на опечатки; vector —
      cosine по HNSW; ранжирование: lexical score + vector score (RLM-смешение), facets
      агрегатом по результату.
- [x] Secondary llmembed: клиент `/v1/embeddings` (OpenAI-совместимый) → `CATALOG_EMBEDDINGS_URL`;
      embed title+brand+description при создании/обновлении товара (sync, retry=1);
      бэкенд недоступен → колонка null, поиск lexical (лог warn, метрика).
- [x] Primary grpcapi: `ListCategories`, `SearchProducts`, атрибуты в `GetProduct`/`ListProducts`.
- [x] Тесты: unit (билдер фильтров, ранжирование, фасеты); интеграционные
      `TEST_PG_DSN` — RU-запросы («коврики для ванны» находит коврики, «видеокарта для i5»
      фильтром по socket и т.п.), фасеты согласованы с total.
- **Проверка:** `make test`, интеграционные на живом PG, `make arch`, `make vet`.

### 2.1 — services/inference: LLM-гейтвей (отдельный сервис)

- [x] Модуль `services/inference` (Go): `cmd/inference` + Clean Arch слои; HTTP-сервер
      OpenAI-совместимый: `POST /v1/chat/completions` (stream SSE passthrough),
      `POST /v1/embeddings`, `GET /v1/models`.
- [x] Роутер алиасов: `hm.t1|hm.t2|hm.embed|hm.judge` → upstream-конфиг; resolution,
      budget_tokens enforcement (обрезка max_tokens), per-request timeout, fallback-цепочка
      (t2-alt → 503), retry=0 (деградация быстрая).
- [x] Учёт: парсинг usage → Prometheus `hm_inference_requests_total`,
      `hm_inference_tokens_total{alias,upstream}`, латентность гистограммами; OTel-спаны
      `llm.call` (pkg/obs); ключи — только env (`*_API_KEY`), в код/доки не попадают.
- [x] Конфиг алиасов — YAML/env (дефолт: hm.t1 → llama.cpp, hm.t2 → vLLM, hm.embed →
      llama.cpp-embeddings; API-апстримы закомментированы как fallback-примеры).
- [x] Тесты: unit (resolution, budget, fallback, SSE-проксирование), интеграция с mock-upstream.
- **Проверка:** `make test`, `make arch`; ручной прогон против локального llama.cpp.

### 2.2 — Self-hosted serving (GPU-хост, вне кластера профилей) + пробы OQ #13/#14

- [x] Скрипт `deploy/serve/serve-t1.sh` — llama.cpp-server с Dory1.0-4B GGUF
      (+ флаги structured output/grammar если есть в PR-сборке), `serve-t2.sh` —
      vLLM с Qwen4-35B-A3B (FP8 или GGUF), `serve-embed.sh` — llama.cpp с
      harrier-oss-v1-0.6b GGUF (эндпоинт embeddings). Доки: README-секция деплоя serving.
- [x] **OQ #14 probe:** Dory в llama.cpp/vLLM — structured output (json_schema) и
      tool-call парсинг; замер latency на loop-count {1, 4, max}. FAIL → hm.t1 =
      Qwen3.5-9B GGUF (конфиг, код не трогаем). Вердикт в OQ #14.
- [x] **OQ #13 probe:** ruMTEB-мини-замер на своих RU-запросах (~30 пар запрос↔товар):
      harrier-oss-v1-0.6b vs Qwen3-Embedding-0.6B vs BGE-M3 (скрипт `deploy/serve/embed_eval.py`
      или go-скрипт). Вердикт в OQ #13, победитель — дефолт hm.embed.
- [x] Загрузка весов: HD-ссылки и размеры в доке serving (Dory BF16/GGUF, Qwen4-35B-A3B
      FP8/GGUF, harrier GGUF) — без втягивания весов в репу.
- **Проверка:** ручной smoke serving-эндпоинтов (curl), вердикты OQ #13/#14 записаны.

### 3.1 — services/assistant: Go/Eino реализация T0/T1

- [x] Модуль `services/assistant`: `cmd/assistant` (composition root, env-швы),
      `internal/domain` (Session, Message, Tier, ChatEvent), `internal/usecase`
      (`Chat` оркестратор; порты `LLMClient`, `Retrieval`→catalog, `Stock`→inventory),
      `internal/adapter/primary/grpcapi` (hm.assistant.v1), `internal/adapter/secondary`
      (llmapi → inference OpenAI-совместимый клиент; grpc-клиенты catalog/inventory).
- [x] **T0 (без LLM):** эвристики интента (ключевые слова, длина, категория-мэтч) →
      catalog `SearchProducts` → шаблонный ответ + ProductCards; путь деградации
      (LLM недоступен) — тот же.
- [x] **T1 (Eino):** граф ChatModel + ToolsNode: structured extraction (json_schema:
      intent, category, filters, price) → tool `search_products` (+ `get_product`,
      `check_stock`) → grounded ответ (только факты инструментов, «не знаю» разрешён).
      Dory loop-count: низкий для T1.
- [x] Роутер тиров: эвристики («собери/подбери/сравни» → SMART при наличии T2, пока
      FAST/STANDARD; мульти-контраинт-маркеры) + явный tier из запроса; TierNotice в стрим.
- [x] Guardrails: system prompt contracts; только tool-схемы; budgets/timeout из
      inference; timeout/5xx → fallback T0 (TierNotice «degraded»); PII не в логи.
- [x] Сессии: in-memory TTL (30 мин), session_id от виджета (uuid), без БД в Ф1.
- [x] Тесты: unit (эвристики, шаблон T0, extraction на mocked LLM, fallback-путь),
      usecase на fake-портах.
- **Проверка:** `make test`, `make arch`, `make vet`; локальный прогон против E2.1.

### 4.1 — Gateway + витрина

- [x] Gateway: secondary grpc-клиент assistant; handler `POST /api/v1/assistant/chat`
      (SSE-прокси: gRPC stream → SSE-события `delta|tool|cards|tier|done|error`;
      `Accept: text/event-stream`), `GET /api/v1/assistant/config` (доступные тиры,
      degraded-флаг по health inference); middleware rate-limit per session;
      `X-Degraded` — по precedent'у.
- [x] Storefront: чат-виджет (client component, React 19, useState; SSE через
      fetch ReadableStream — EventSource не умеет POST), свитчер «быстро/умно»,
      рендер карточек товара в ленте (переиспользование карточной вёрстки каталога),
      RU-тексты; плавающая кнопка + панель.
- [x] REST каталога: `GET /api/v1/categories`, расширение `GET /api/v1/products`
      (`q`, `category_id`, `filters`, `sort`) → витринный `fetchProducts` (lib/api.ts)
      получает поиск (бокс — Ф2, API готово).
- [x] Тесты: unit gateway-хендлера (SSE-маппинг, rate-limit), storefront — ручная
      проверка сценариев.
- **Проверка:** `make test`, ручной e2e-прогон стека на full-профиле.

### 5.1 — Профили, smoke, RAM, закрытие Ф1

- [x] `deploy/docker-compose.yml`: + assistant (50061), + inference (8091) во ВСЕ
      профили (composition immutable, ADR 2026-12-11); env-плейсхолдеры serving-URL
      (`.env.example`: `HM_T1_URL`, `HM_T2_URL`, `HM_EMBED_URL`); serving на GPU-хосте —
      вне compose (URL-конфиг).
- [x] `devst deploy check` + сводка расхождений модель↔compose — ноль.
- [x] `deploy/smoke.sh`: + assistant-шаг — T0-запрос «коврики для ванны» (карточки
      приходят), degraded-проверка (serving выключен → T0 + `X-Degraded`); T1-шаг
      опционально (env `SMOKE_WITH_LLM=1`).
- [x] RAM-замеры по ритуалу профилей (`docker stats`) → §2 `04-deploy-profiles.md` — сняты
      2026-12-15 на живом FULL-стеке (21 контейнер, ~850 МБ idle; assistant 3.9 МБ,
      inference 3.2 МБ — ожидания ~20 MiB перекрыты с запасом).
- [x] k6 `load/assistant.js` — chat rate + p95 по тирам (деградированный режим и с LLM).
- [x] Coverage: `make coverage` + `devst coverage` (зоны в devst.json — при необходимости
      include новых сервисов).
- [x] Доки: панель/карта/лог; при отклонениях от дизайна — ADR.
- **Проверка (DoD Ф1):** `make build`/`vet`/`test` зелёные; интеграционные на живом PG;
  `make arch` 0; `devst check` 0; smoke зелёный на full (+lite/nano без serving — T0-режим);
  сценарий «коврики для ванны» работает end-to-end в T0 и T1.

### 6.1 — Фаза 2: py-реализация, T2-агент, evals, rerank, поиск-бокс

- [x] `assistant-py/` (вне Go-arch, как storefront): pyproject (LangGraph 1.0 + LangChain
      core + grpcio), buf-шаблон + python-плагины (remote: protocolbuffers/python,
      grpc/python), gRPC-сервер на hm.assistant.v1; паритет T0/T1 + **T2-агентный цикл**
      (многократные tool calls, бюджеты); compose-профиль `assistpy` (full/lite);
      env `ASSISTANT_ADDR` — переключатель реализаций.
- [x] T2 в Go/Eino тоже (паритет): агентный цикл поверх ToolsNode.
- [x] Tool `validate_pc_build`: детерминированный валидатор поверх атрибутов (socket↔CPU,
      ram_type↔материнка, psu_w ≥ ΣTDP+запас, form factor, PCIe) — таблица правил в Go
      (и зеркально в py); сид-компоненты из E1.1.
- [x] Evals: `docs/evals/golden-set.jsonl` (~100 RU-кейсов: поиск/консультация/ПК/отказы/
      grounding), runner `make eval` (judge = hm.judge, Qwen4-35B-A3B; метрики:
      groundedness, tool-precision, отказы; отчёт md) — регресс-гейт при смене
      промпта/модели (CI-джоба — когда решится OQ #5).
- [x] Rerank (опция, по вердикту демо-качества): inference ручка `/v1/rerank`,
      Qwen3-Reranker-0.6B; если serving-поддержка слабая — эксперимент с альтернативой,
      включается флагом.
- [x] Поиск-бокс витрины: `q` + фасетные фильтры UI по `/api/v1/products`.
- [x] Бенчмарк go vs py: golden subset, p50/p95 латентность по тирам + tool-precision →
      сводка в arch/05.
- **Проверка (DoD Ф2):** обе реализации зелёные на golden set; T2-сценарий «подбери
  части для ПК» end-to-end; evals-гейт зелёный; бенчмарк-сводка записана.

### 7.1 — Фаза 3 (опции, бронируются отдельно по одной)

- [x] MCP-экспорт инструментов ассистента.
- [x] Tool `add_to_cart` (JWT-авторизация юзера, cart service).
- [x] Инлайн-judge (переклассификация стрима guard/judge-моделью на лету).
- [x] Prompt-кэш (SGLang radix при переключении serving или provider-side кэш).
- [x] GPU-serving compose-профиль (если появится GPU-хост в связке с кластером).

## Риски и гейты

| Риск | Гейт | План Б |
|---|---|---|
| Dory: PR-сборки runtime, structured output (OQ #14) | probe E2.2 **до** E3.1 | hm.t1 → Qwen3.5-9B конфигом |
| ruMTEB-качество harrier на RU (OQ #13) | probe E2.2 | hm.embed → победитель замера |
| pgvector/pg_trgm отсутствуют в PG-образе | E1.1 первый шаг | сменить образ на pgvector-совместимый (ADR-пометка) |
| RAM-бюджет nano/edge с новыми сервисами | замеры E5.1 | assistant+inference ~40 MiB — уложиться; иначе профильно отключить векторную часть |
| Latency T1 на self-hosted GPU (одна карта, два сервиса) | замер E5.1 | loop-count Dory вниз / квант ниже / T1 на CPU-llama.cpp |
| API-ключи | — | дефолт self-hosted — ключи опциональны, env-only |

## Критерии готовности (весь план)

1. DoD Ф1 (см. 5.1) — ядро в проде всех профилей.
2. DoD Ф2 (см. 6.1) — T2 + двойная реализация + evals-гейт.
3. Все гейты OQ #13/#14 закрыты вердиктами; OQ #10 закрыт решением «поиск в catalog»
   (прямой доступ к БД каталога — event-фид для индексации не нужен, Ф1).
4. Финальные ритуалы: ADR при отклонениях, карта/панель/лог, `devst check` 0.

## Осознанные НЕ-цели

- Голос/мультимодальный чат, картинки в диалоге.
- Авторизация чата (анонимные session_id; cart-действия — Ф3 с JWT).
- Персонализация/рекомендации по истории юзера (analytics-связка — отдельное решение).
- Realtime-векторная переиндексация по событиям (пишем sync-embed в catalog).
- Обучение/файнтюны моделей (только инференс готовых весов).
- CI-джобы для evals до решения OQ #5.
