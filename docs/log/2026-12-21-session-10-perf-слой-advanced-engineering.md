# Сессия 10 (2026-12-21): perf-слой — «продвинутый инженерный уровень» M0–M5 за один прогон

> **Суть:** исполнен [perf-layer-grand-plan](../roadmap/perf-layer-grand-plan.md)
> целиком (протокол решений автора внутри): двухуровневый кэш catalog (L1
> singleflight-LRU + L2 Redis) с event-driven инвалидацией по шине, nginx OSS
> edge единым фронтом (:3000) с proxy_cache медиа/статики, next/image+sharp
> (AVIF/WebP), sticky connections (ip_hash compose / sessionAffinity k8s) и
> chaos-верифицированный failover. Всё A/B-замерено k6 и вписано в §6 плана.
> Коммиты: de8b437 (план) → 962ba51 (M0) → 5e7640b (M1+M2) → 475dc5e (M3) →
> a066bbc (M4) → см. log ниже.

## Что сделано (по милям)

- **Проектирование (de8b437):** moonshot-дока perf-layer-grand-plan.md —
  диагноз, ИКР, границы Clean Arch (порты кэша в usecase, адаптеры secondary),
  план M0–M5, компромиссы; раунд вопросов автора (периметр/движок/инвалидация/
  очередь) — ответы дословно в §9. Сразу принята к исполнению гига-сессией.
- **M0 базлайн (962ba51):** два k6-прогона catalog-hit. Первый вскрыл дефекты
  сценариев: хардкод SKU из мёртвого сида (каждый browse 404) и think 0.5–2с с
  maxVUs=400 — генератор физически не достигал цели 1000 iter/s. Сценарии
  переведены на живой universe (setup() из каталога; карточки по uuid как
  витрина; orders по SKU) + thinkHammer. Честный «до»: пул PG 9/9, ~2000 qps
  SQL при hold, p95 6.65мс, 200 ошибок.
- **M1+M2 кэш (5e7640b):** порт ProductCache в usecase/catalog; адаптер
  inproccache (container/list LRU, TTL+jitter, cap 4096) + singleflight
  (golang.org/x/sync → direct, dependencies.md); detached-context fetch для
  со-ждущих; метрики hm_cache_* в pkg/obs; записи инвалидируют карточку+фиды;
  GetBySkus (цены саги) — принципиально без кэша. L2 — rediscache-декоратор
  (go-redis, TTL 60с > L1 15с, прогрев L1 на L2-хите, coarse-флаш через
  индекс-множество). События hm.catalog.events (catalog.product.changed):
  публикация после записи, подписка catalog-cache в каждой реплике, HANDLE
  идемпотентен; BROKER_TYPE-шов kafka|nats как у checkout. Тесты: singleflight
  (N горутин → 1 origin), инвалидация, ошибки не кэшируются, canonical-ключи,
  miniredis для L2. Замеры: ошибки 200→0, p95 6.65→3.71мс, PG ~2000→~4 qps,
  L1 hit 99.8%; живые проверки: ключ hm:cc:p:<uuid> в Redis, событие → сброс L1.
- **M3 edge (475dc5e):** deploy/nginx/edge.conf — единый фронт :3000 (compose):
  proxy_cache /media/ и /_next/static (x-cache HIT живой проверен), API/SSR
  pass-through, health — напрямую в gateway; k8s base/ingress.yaml +
  cluster.yaml :80→30090; витрина — next/image ×6 + sharp (AVIF→WebP по
  Accept, живой прогон); /media/* rewrite витрины закрыл до-существовавший
  разрыв (путь не проксировался ничем, next/image internal fetch получал 404);
  Grafana-дашборд cache-layers.json; deps-реестр дочищен (sharp, nginx, nats,
  eino-ext-openai; deps check 37/0).
- **M4 sticky (a066bbc):** edge.conf — ip_hash + runtime DNS resolve (zone для
  shared memory; scale storefront без рестарта edge), access-лог с таймштампом
  и upstream_addr; k8s — sessionAffinity ClientIP 3ч на catalog Service
  (L1-реплики греются; корзина в Redis — sticky вопрос скорости, не
  корректности); load/storefront-pages.js — SSR-цепочка через edge. Chaos:
  приклейка 4/4; kill приклеенной на 30-й секунде — **0 ошибок из 913**
  (прозрачная переприклейка); обе мертвы ~74с — 351×502, восстановление сразу
  после старта реплики. Наблюдения: SSR-насыщение ~12 iter/s при цели 60
  (кэш страниц — следующий кандидат), 429 на products не воспроизвёлся
  повторным штурмом.
- **M5 витрина (этот коммит):** deploy.model.json — edge-сервис + маршруты / и
  /api через edge, storefront внутренний (canon-проекция перегенерирована);
  README-раздел «Perf layer» с таблицей замеров; ADR 2026-12-21 в decisions.md;
  universe 14.4/14.8 → ✅; Grafana cache-layers под provijening.

## Грабли сессии

- k6 `discardResponseBodies` обнуляет тело и в setup() — universe не читался;
  discard снят из сценариев (тела маленькие, генератор на хосте).
- nginx OSS: `resolve` в upstream требует `zone` (shared memory) — без неё
  `nginx -t` падает; nginx не пересоздаётся compose'ом при правке bind-mount
  конфига — `nginx -t && nginx -s reload`.
- Docker stop при нагрузке может висеть дольше таймаута (WSL под k6) —
  Timestamp'ыFinishedAt отстают от факта kill'а; читать факт из edge access-лога.
- spike.js через edge — orders-сценарий: упирается в checkout (совпадает с
  baseline профиля деплоя), витрину не нагружает; для витрины —
  storefront-pages.js.

## Проверено

- Go: build/vet/test 16 модулей (финальный прогон в конце сессии — зелёный);
  arch check — границ нет; deps check 37/0.
- Витрина: vitest 27/27, oxlint 0 ошибок (1 пре-существующий warning в
  PromoCarousel — не из этого диффа); e2e Playwright 34 спеки против живого
  стека через edge.
- Живые проверки M2/M3/M4: Redis-ключи, событие→инвалидация, x-cache HIT,
  AVIF/WebP content-type, приклейка и failover в edge access-логе.

## Что осталось

- k3d-профиль живым прогоном (манифесты готовы: ingress + sessionAffinity;
  хост занят compose-стеком в этой сессии).
- Кэш SSR-страниц витрины на edge (observation про ~12 iter/s).
- AI phase-1 и test-coverage-grand-plan — в очереди (панель «Сейчас»).
