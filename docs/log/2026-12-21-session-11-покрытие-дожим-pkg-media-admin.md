# Сессия 11 (2026-12-21): покрытие — дожим pkg/media/admin + secondary-свит

> **Суть:** ответ на «какое покрытие? если маленькое — увеличь»: честный
> WSL-замер после perf-сессии (integration-профили впервые слились честно),
> дожим [test-coverage-grand-plan](../roadmap/test-coverage-grand-plan.md)
> по фазам T6 (pkg), T5-хвостам (media, admin grpcapi) и T2-хвостам
> (secondary-свит нулей). **Ядро 42.0 → 62.1% — цель «≥60% ядра»
> достигнута**; secondary 16.4 → **59.5%** (цель 55 ✅); пороги-полы в
> devst.json подняты под факты (83/73/59/56). Найден и починен реальный
> баг пагинации notifications.

## Диагноз и фикс замера

- Хостовый `coverage.sh` терял integration-профили (docker из Git Bash) и
  падал на merge (`python` отсутствует в WSL) — раннер стал переносимым:
  python3/python авто-детект; канонический прогон — WSL с `GO=go.exe`
  (interop, cwd-трансляция работает).
- kafka-брокер анонсировал `kafka:9092` хост-клиентам — те уходили в
  несуществующий DNS после получения метаданных. Фикс: dual-listener в
  compose (`HOST://:9094`, advertised `localhost:9094`), внутренний контракт
  `eventbus:9092` не тронут; service-темы (hm.orders.events,
  hm.catalog.events) пересозданы после рестарта брокера (auto-create
  выключен — KRaft дефолт).
- devst coverage зоны не сматчились с ключами отчёта (vendor-префикс
  отрезается тулзой, doublestar не ловит) — известный gap M-0148; цифры
  слоёв сняты прямым разбором merge-профиля; devst.json exclude дополнен
  `api/gen/**` + `services/*/cmd/**` (по плану T0: ген и composition root
  сознательно вне замера).

## Что добавлено (тесты)

- **pkg (36.4 → 56.4):** obs/cache.go — метрики (counter-семейства, inflight
  gauge); kafka — toMessage (framing→neutral), backoff (линейный, capped),
  Subscribe-контракт без брокеров, **интеграционный publish→subscribe
  roundtrip** против живого брокера через HOST-listener (тема создаётся
  kadm — franz-go не создаёт, auto-create выключен); postgres — DSN
  контракты + integration (pool ping + Probe) против compose PG;
  config — env-дефолты и override; server — codeOf + unaryTimer
  outcome-лейблы (источник Grafana-панелей).
- **media (0 → полностью):** httpapi (upload→serve, immutable header,
  400 без file-поля, 404 мимо) на фейковом Store-порту; localstore
  (content-addressed, resize-longest-side без апскейла, дедуп по хэшу,
  ErrUnsupported, path-traversal guard) на реальном ресайзе.
- **admin grpcapi (0 → ~полностью):** bufconn с тремя фейковыми
  downstream-сервисами — проксирование orders/stock/notifications,
  wrap downstream-failure → Unavailable, campaigns lifecycle
  (create→activate→delete) + NotFound маппинг + invalid-window →
  InvalidArgument.
- **secondary-свит нулей (T2-хвосты, runner 4→9 свитов):** auth
  (users lifecycle + username-taken + refresh-токены: insert/find/
  revoke/revoke-all), admin (campaigns SQL-жизненный цикл:
  create/list/set-active/get/delete + ActivePromotions с дропом
  неизвестных SKU + ErrNotFound после delete), notifications
  (dedup per (order, event) — at-least-once relay безопасен + keyset
  пагинация страниц без overlap + bad-cursor 400), payments
  (pending-upsert идемпотентный, double-charge guard, charged-save,
  ErrNotFound, vanished-order save fail + webhook delivery dedupe),
  analytics (delivery-id dedupe, агрегаты per status, totals).
  Scratch-БД au/ad/nt/pm/an в раннере.

**Реальный баг из теста (принцип №2):** keyset-курсор notifications
ездил по lookahead-строке (limit+1) вместо последней отданной — каждая
граница страницы теряла запись фида. Фикс `feed.go` + регрессионный
тест пагинации.

## Цифры (unit + integration merge)

| Слой | Бейзлайн 18.12 | Сейчас 21.12 | Цель плана |
|---|---|---|---|
| domain | 83.6 | 83.6 | 90 |
| usecase | 71.8 | **73.7** | 80 |
| primary | 55.8 | **60.9** | 65 |
| secondary | 16.4 | **59.5 ✅** | 55 |
| pkg | 36.4 | **56.4** | 75 |
| **ядро** | **42.0** | **62.1 ✅** | ≥60 |

Пер-свит secondary (2026-12-21): catalog 42.7, reviews 53.8, checkout 33.0,
inventory 60.8, auth 38.7, admin 50.4, notifications 54.1, payments 23.5,
analytics 57.6.

## Грабли

- franz-go не создаёт темы и не имеет admin-клиента в kgo — kadm (вложенный
  модуль того же репо, test-only); kadm.NewClient принимает *kgo.Client.
- fake-репозиторий campaigns должен выдавать UUID-идентификаторы — usecase
  валидирует uuid.Parse на SetActive/Delete.
- nginx-хост-доступ к брокеру: advertised listener решает всё — без
  HOST-листенера хост-клиент не работает в принципе.
- **Arch-check ловил нарушения только по свежему графу**: «arch ✓» в
  perf-сессии гонялся на протухшем индексе (analyze не запускался после
  коммитов) и не видел новых файлов. После честного analyze вскрылось 44
  нарушения: (а) мои кэш-адаптеры импортировали pkg/obs — матрица
  adapter-secondary его запрещает; починено хуками (адаптер зовёт
  `func(hit)`, cmd подключает obs — граница не ослаблена, hm_cache_*
  метрики прежние); (б) матрица не знала тестовых импортов (bufconn, net,
  miniredis, multipart, image/png...) — белые списки ролей дополнены под
  факты (включая владельческие T3-свиты), canon перегенерирован. Урок:
  arch check зелёный только на свежем analyze.

## Проверено

- pkg целиком, media, admin — go vet + go test зелёные (включая живой
  kafka roundtrip и PG integration).
- Полный sweep: merge без дублей (9189 блоков, 28082 дубля свёрнуты).
- smoke EXIT=0 после рестарта kafka-брокера (события checkout живы).

## Что осталось

- pkg → 75: server.Run lifecycle.
- primary → 65: auth grpcapi + gateway seller.go (104 stmts).
- usecase → 80 / domain → 90: дожимы T4/T8.
- payments 23.5 (адаптер тонкий, но webhook-статусы можно дожать) — опция.
- devst zone-glob (M-0148) — пороги в конфиге станут активными после фикса.
