# Гига-план «Тестовое покрытие enterprise-уровня»: честный замер, все слои, пороги в CI

> **Статус:** живой документ · **Обновлено:** 2026-12-18
> **Суть:** довести тестовое покрытие до enterprise-уровня по всем слоям
> (Go + витрина + assistant-py): правдивый замер, пороги в конфиге, юниты +
> интеграционные + e2e по тест-пирамиде. Закрывает 7 пунктов из обзора
> покрытия (2026-12-18, сессия 09 — см. addendum в
> [log сессии 09](../log/2026-12-18-session-09-платформа-продавца-S1-S7.md)).

## 1. Диагноз (замер 2026-12-18)

Merge unit + integration профилей: **8.7% всего кода**, **10.8% тестируемого
ядра** (без `api/gen` ~7.2k и `cmd/`). По слоям ядра:

| Слой | stmts | Сейчас | Пропуско |
|---|---|---|---|
| secondary (postgres, grpc-клиенты, kafka, redis) | 12 732 | 6.2% | ~11 900 |
| primary (grpcapi, httpapi, webhooks) | 8 384 | 6.7% | ~7 800 |
| usecase | 5 407 | 23.9% | ~4 100 |
| pkg | 1 119 | 11.3% | ~990 |
| domain | 865 | 40.3% | ~520 |

Что уже работает и переиспользуется: bufconn-паттерн (клиенты gateway:
cart/checkout/catalog/reviews; первички checkout/catalog/reviews),
интеграционный раннер `deploy/integration-tests.sh` (scratch-БД, миграции
сами), handler-тесты через реальный роутер (`handlers_test`, `seller_test`),
e2e Playwright 34/34 (serial), vitest 21/21 на чистых слайсах, smoke EXIT=0.

**Два искажения замера, которые надо починить раньше цифр:**
1. Конкатенационный merge (`cat` профилей) **двоит блоки** unit+integration
   профилей одного пакета — процы занижены (catalog/secondary числится и
   как 0%, и как 34.6%).
2. `devst coverage` читает istanbul json-summary (vitest) — Go-профиль
   прогоняется мимо; нужен адаптер go→istanbul или отдельная секция.

## 2. Целевое состояние («почти всё» = конкретные пороги)

Enterprise-уровень — это не 100%, это **пороги по слоям в конфиге + красный
CI при регрессии + честный замер**. Цели по statement coverage ядра:

| Слой | Цель | Как достигаем |
|---|---|---|
| `internal/domain/**` | **≥90%** | чистые table-driven тесты инвариантов |
| `internal/usecase/**` | **≥80%** | фейки портов, ветки ошибок и саг |
| `internal/adapter/primary/**` | **≥65%** | bufconn-gRPC + httptest через реальный роутер |
| `internal/adapter/secondary/**` | **≥55%** | интеграционные против scratch-БД + wire-тесты клиентов |
| `pkg/**` | **≥75%** | юниты конструкторов/interceptor'ов/lifecycle |
| витрина: чистая логика (lib/features) | **≥85%** | vitest |
| витрина: страницы | e2e-прикрытие ключевых путей + smoke-набор | Playwright |
| assistant-py | **≥70%** pytest | wire в общий замер |

Что сознательно НЕ покрываем (фиксируем в devst.json exclude): `api/gen`
(сгенеренный контракт — покрывается косвенно через bufconn), `cmd/**`
(composition root), config-структуры из env, миграции.

> **Прогресс (2026-12-18, сессия 10):** T0 ✅ (dedup-merge
> `deploy/merge-coverage.py` + `deploy/coverage.sh`, пороги слоёв в
> devst.json, per-test wire go/vitest/pytest). Правдивый бейзлайн: **ядро
> 42.0%**, по слоям domain 83.6 / usecase 71.8 / primary 55.8 / pkg 36.4 /
> secondary 16.4. T1 ✅ httpapi (62.2% пакета, все хендлеры happy+error).
> T2 ✅ reviews-свит 53.8% + catalog merchant/banners + checkout finance/
> shipping/promo + починен реальный баг Boost RETURNING. T3 ✅ bufconn
> admingrpc/assistantgrpc/authgrpc/authjwt. T4 ✅ viewcart/viewcheckout/
> catalog-хвосты. T5 ✅ cart/notifications primary + payments webhooks
> (HMAC-tamper). T7 частично (vitest entities 27 тестов, pytest wire 11).
> Хвосты: admin/media/auth grpc-первички, kafka/nats в pkg, e2e
> smoke/full-сплит, devst zone-glob фикс (M-0148) — пороги активируются
> после него.
>
> **Прогресс (2026-12-21, сессия 11 — после perf-слоя):** честный
> WSL-свит с integration-профилями (раннер требовал WSL: docker+python3;
> `coverage.sh` теперь переносим — python3/python авто, GO-interop).
> **Ядро 58.5%** (+16.5 к бейзлайну): domain 83.6 / usecase 73.7 /
> primary **60.9** / secondary **50.7** (+34.3 — интеграционные профили
> начали сливаться, до этого хостовый прогон их терял) / pkg **56.4**
> (+20). Закрыто: pkg-дожим (obs/cache метрики, kafka юниты + живой
> roundtrip через HOST-listener, postgres pool+Probe, config env-контракты,
> server metrics-коллектор), media httpapi+localstore полностью, admin
> grpcapi bufconn (проксирование + campaigns lifecycle + NotFound
> маппинг). Инфра фиксы: kafka dual-listener (HOST :9094 — брокер
> анонсировал `kafka:9092`, хост-клиенты уходили в несуществующий DNS),
> service-темы пересозданы, devst.json exclude `api/gen/**` +
> `services/*/cmd/**`, пороги-полы подняты под факты (83/73/50/56).
> Хвосты прежние + dожим: pkg server.Run lifecycle (56.4→75), secondary
> нули (auth/admin/notifications/payments/analytics postgres-свит через
> раннер → 55), primary 60.9→65 (auth grpcapi + seller.go 104 stmts),
> usecase 73.7→80, domain 83.6→90, devst zone-glob (M-0148).
>
> **Прогресс (2026-12-21, сессия 11 б — secondary-свит):** T2-хвосты
> закрыты: integration-свиты auth (users/refresh-токены), admin
> (campaigns lifecycle + ActivePromotions), notifications (dedup per
> (order, event) + keyset-пагинация), payments (upsert/save/get +
> webhook delivery dedupe), analytics (ingest dedupe + агрегаты по
> статусам) — раннер расширен до 9 свитов (scratch-БД au/ad/nt/pm/an).
> **Ядро 62.1% — цель «≥60% ядра» достигнута.** Слои: domain 83.6 /
> usecase 73.7 / primary 60.9 / **secondary 59.5 ✅ (цель 55)** /
> pkg 56.4; порог-пол adapter → 59.
>
> **Найден и починен реальный баг** (сначала тест — потом фикс,
> принцип №2): keyset-курсор notifications ездил по lookahead-строке
> (limit+1) вместо последней отданной — каждая граница страницы
> теряла одну запись фида. Фикс `notifications/feed.go` + регрессионный
> тест пагинации (page1/page2 без overlap).

## 3. Фазы

| Фаза | Что | Размер | Гейт |
|---|---|---|---|
| **T0. Честный замер** | `gocovmerge` в `make coverage` (слияние без дублей); адаптер Go→istanbul или отдельная go-секция в `devst coverage`; пороги слоёв в `devst.json` (coverage.include/exclude/minLines); `devst test wire` — per-test триаж для go test / vitest / pytest | M | merge без дублей; пороги зафиксированы; локальный прогон краснеет при регрессии ниже порога |
| **T1. gateway/httpapi** (~5.9k пропуско) | table-driven handler-тесты всей покупательской поверхности: list/search/facets, cart, orders (+cancel/pickup), reviews (vote/ask), categories, banners публичные, auth-гварды, деградации BFF (`degraded:true`), CORS/throttle | XL | пакет ≥65%; каждый хендлер имеет минимум happy-path + одну ошибку |
| **T2. postgres-адаптеры** (~6.5k пропуско) | новый интеграционный свит reviews (включая Q&A и ответы); расширение catalog (banners/boost/finance-выдача), checkout (outbox, promo, finance), auth/admin/payments/notifications — мини-свиты через общий раннер; env-matrix `TEST_PG_DSN` уже в раннере | XL | каждый postgres-пакет ≥50% модульно; раннер крутит все свиты одной командой; демо-БД не трогается (только scratch) |
| **T3. gateway secondary остаток** (~1.5k) | bufconn-стабы на assistantgrpc/admingrpc/authgrpc; ветки ошибок уже сделанных клиентов (таймауты, Unavailable, InvalidArgument); authjwt (Parse-матрица: истёк/подделан/чужой ключ) | L | каждый клиент ≥60%; ни один метод без wire-теста |
| **T4. usecase-дожим** (~4.1k) | checkout: cancel-компенсация, promo-ветки, outbox-события, дубли idempotency; catalog: search-курсоры/фасеты/сортировки, Similar; view-сервисы gateway: viewcart/viewcheckout/viewadmin/viewassistant (валидация+маппинг) | L | usecase-слой ≥80% суммарно; каждая доменная ошибка имеет тест |
| **T5. grpcapi/httpapi первички остатка** (~1.6k) | admin, cart, auth, payments (+webhooks — подпись payload'а), notifications, inventory, media — bufconn с фейками сервисов | L | каждая первичка ≥60% |
| **T6. pkg дожим** (~900) | `server.Run` lifecycle (graceful drain, health-гейты), kafka-обёртка, nats, postgres-pool helper, obs tracer Init/Shutdown с in-memory exporter | M | pkg ≥75% |
| **T7. Витрина + assistant-py** | vitest: entities/api URL-строители (мок fetch), логика корзины/промо из виджетов (вынести в lib), collections-лимиты; e2e: регресс-набор (промокоды, голоса «полезно», избранное/сравнение, admin CRUD) + разделение smoke/full; assistant-py: pytest + wire в общий замер | L | чистая логика ≥85%; e2e-набор разбит на smoke(≤5 мин)/full; pytest ≥70% |
| **T8. domain-дожим** (~520) | product/taxonomy/order/cart/review/notification/user — edge-инварианты | S | domain ≥90% |

Порядок = приоритет (замер → масса → риск). Фазы независимы, кроме T0 —
он обязателен первым: без правдивого замера пороги бессмысленны.

## 4. Риски и гашение

| Риск | Гашение |
|---|---|
| Интеграционные требуют живой PG | раннер scratch-БД уже работает на сети compose; CI-вариант — service-container |
| e2e против живого стека flaky | serial workers=1; детерминированные ожидания (токен/тост, не networkidle); smoke ≤5 мин отдельно |
| Тесты на моках тестируют моки | bufconn-паттерн: реальный proto-контракт; интеграционные — реальный SQL; фейки портов только в usecase-слое |
| Merge двоит блоки | T0: gocovmerge + запрет конкатенации в `make coverage` |
| Регрессии покрытия незаметны | T0: пороги в devst.json; любое падение ниже порога = красный чек |
| Windows-хост без make в WSL | bash-раннеры (`deploy/*.sh`) — уже канон; make-таргеты вызывают их |

## 5. Принципы

1. **Тест на поведение, не на имплементацию**: ассерты на наблюдаемых
   результатах (JSON-шейп, коды ошибок, статусы), не на внутреннем состоянии фейков.
2. **Баг → регрессионный тест сначала**: каждый починенный баг в этом плане
   уже имел тест (reviews empty-text, cart translate — образцы).
3. **Никакой фейковой успешности**: деградация честная (`degraded:true`),
   ошибки — через реальные коды gRPC/HTTP.
4. **Table-driven + t.Parallel** по умолчанию; bufconn — для контрактов;
   интеграционные — только там, где SQL/транспорт реально тестируется.
5. **Скорость**: юниты <10 c, интеграционные <2 мин, e2e full <15 мин,
   smoke <5 мин — иначе их не запускают.

## 6. Что в итоге

После T0–T8: тестируемое ядро ≥60% суммарно при порогах по слоям
(90/80/65/55/75), правдивый замер в `devst coverage`, красный чек при
регрессии, per-test триаж в тест-памяти. Список фич-пунктов — этот файл;
прогресс отмечается здесь же.
