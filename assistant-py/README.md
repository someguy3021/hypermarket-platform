# assistant-py — LangGraph реализация мозга hm.assistant.v1

Вторая реализация ассистента (roadmap, этап E6): **тот же контракт** `hm.assistant.v1`,
**те же события**, другой рантайм — Python + LangGraph 1.0. Переключение — конфиг
деплоя (`GATEWAY_ASSISTANT_ADDR=assistant-py:50062`), gateway разницы не знает.

## Границы

- Сервис **вне Go-arch-модели** (как storefront) — решение ADR 2026-12-15.
- Правила PC-валидатора и тест-векторы — **общий контракт** с Go:
  `services/assistant/internal/usecase/assistant/testdata/build_cases.json`
  гоняется в тестах обеих реализаций (`tests/test_validator.py`), дрейф невозможен.
- События 1:1 с Go-вариантом: `tier → delta|tool|cards → done|error`.

## Запуск (локально, для бенчмарка против Go-варианта)

```bash
pip install -e ".[dev]"
# стабы генерируются из proto (нужен grpcio-tools, входит в install):
python -m grpc_tools.protoc -I ../api/proto \
  --python_out=assistant_py/gen --grpc_python_out=assistant_py/gen \
  ../api/proto/hm/assistant/v1/assistant.proto \
  ../api/proto/hm/catalog/v1/catalog.proto \
  ../api/proto/hm/inventory/v1/inventory.proto \
  ../api/proto/hm/cart/v1/cart.proto

INFERENCE_URL=http://localhost:8091 \
CATALOG_ADDR=localhost:50051 \
INVENTORY_ADDR=localhost:50052 \
python -m assistant_py.server   # gRPC :50062
```

## Тесты

```bash
pytest   # валидатор гоняет общий fixture; мозг — на фейковом LLM, без сети
```

## Конфиг (env)

| Переменная | Дефолт | Что |
|---|---|---|
| `GRPC_ADDR` | `:50062` | порт hm.assistant.v1 |
| `INFERENCE_URL` | `http://localhost:8091` | inference-гейтвей (OpenAI-совместимый) |
| `CATALOG_ADDR` / `INVENTORY_ADDR` / `CART_ADDR` | localhost:… | downstream gRPC |
| `T1_MODEL` / `T2_MODEL` | `hm.t1` / `hm.t2` | алиасы тиров в гейтвее |
| `JUDGE_MODEL` | `hm.judge` | алиас ответного судьи (inline judge) |
| `ENABLE_CART_TOOL` | `1` | тул add_to_cart в T2 |
| `MAX_AGENT_ROUNDS` | `6` | бюджет tool-раундов T2 |

## Семантика тиров (паритет с Go)

- **T0 fast** — без модели: эвристики → `SearchProducts` → шаблонный ответ + карточки.
- **T1 standard** — один tool-проход: `Complete(tools)` → dispatch → ответ из последнего
  прохода (без дублирующего вызова).
- **T2 smart** — агентный цикл до `MAX_AGENT_ROUNDS`, тула `validate_pc_build`
  (детерминированный валидатор) и `add_to_cart`; при исчерпании бюджета —
  принудительный ответ без тулов.
- Деградация: недоступен LLM → `TierNotice(degraded)` + T0-ответ.
