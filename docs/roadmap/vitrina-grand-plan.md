# Гига-план витрины: от «пет с двумя страницами» до «рекрутер офигевает»

> **Статус:** живой документ · **Обновлено:** 2026-12-18
> **Суть:** разрыв между петом и планкой «рекрутер с сеньором охуевают», и план его
> закрытия. Каталог фич — в [ozon-feature-universe.md](./ozon-feature-universe.md)
> (206 фич: ✅ ≈ 50 · 🟡 ≈ 30 · ❌ ≈ 126). Приоритет фаз — «вау на единицу работы».
> Сроков в неделях нет сознательно: только порядок фаз, размеры (S/M/L) и гейты.

## 1. Диагноз (честно)

- **UI выглядит дёшево.** 6 компонентов на MUI, но все страницы ещё самописные
  Tailwind-классы: system-font, эмодзи-иконки (💬 ➤), нет бренд-шрифта, нет
  скелетонов, тостов, системных пустых состояний, футер — одна строка.
- **Нет тёмной темы.** Must-have 2026. Реализуется штатно через MUI `colorSchemes`.
- **Нет мобильной версии.** Гриды адаптивны, но хедер/навигация desktop-first.
- **Хвост самописного.** Очередь рестайла: layout (AppBar+футер), home, search,
  product, cart, orders, login, admin, not-found — 9 позиций, MUI-first.

## 1.1 Что уже хорошо (не всё потеряно)

- Платформа: сага с идемпотентностью, oversell-safe резервы (-race тесты), outbox→Kafka→
  notifications с дедупликацией, OTel+Jaeger+Prometheus+Grafana, k3d+kustomize+HPA, k6,
  CI (buf breaking, -race). Арх-модель с енфорсом: clean для Go + fsd для витрины.
- Витрина: Next 15 + React 19 + MUI v9 + Tailwind 4, SSR, гибридный поиск (FTS+вектора),
  BFF-деградация, e2e 27/27 на живом скелете, MUI Rating в карточке «как настоящий».

## 2. Критерий готовности («сеньор рядом»)

- На телефоне выглядит как приложение Ozon: нижний таб-бар, бургер, стики-хедер,
  скелетоны при загрузке, тосты на действиях.
- Тёмная тема: переключатель в хедере, системный пресет по `prefers-color-scheme`,
  без FOUC (инлайн-скрипт до гидрации).
- Lighthouse mobile ≥ 90 (perf/a11y/best-practices/SEO) на home/product/search.
- Все цвета через palette-токены MUI (ноль raw-hex в `src/`, кроме theme.ts).
- Регрессионная сеть: e2e 27/27, oxlint 0/0, tsc, arch check ✓ на гейте каждой фазы.

## 3. Фазы A–H

| Фаза | Что | Размер | Гейт |
|---|---|---|---|
| **A. UI-полиш** | тёмная тема (colorSchemes + no-FOUC + raw-hex purge), полная мобилка (нижний таб-бар, бургер-drawer категорий, стики-хедер AppBar), скелетоны (loading.tsx + Skeleton), тосты (Snackbar), MUI Icons вместо эмодзи, бренд-шрифт (next/font Inter), футер с колонками, красивые пустые состояния и 404, restyle 8 страниц MUI-first | L | Lighthouse mobile ≥ 90; скрины light/dark/mobile committed; e2e 27/27; oxlint 0/0; tsc; arch ✓ |
| **B. Каталог-глубина** | мега-меню категорий (API уже есть), фасетный UI + сортировки, галерея товара (SVG-ракурсы из генератора), похожие товары (pgvector), «часто вместе» (analytics co-purchase), Schema.org, slug-URL | L | новые e2e (фасеты/сортировки/галерея), Lighthouse держится, скрины |
| **C. Шоп-флоу** | страница чекаута (адрес/доставка/оплата — MUI-формы), промокоды (модуль discounts), qty +/- и удаление строк, «осталось N», buy-now, повтор/отмена заказа, избранное/сравнение/недавно смотрели | L | e2e на промокод+избранное; скрины |
| **D. Доставка/ПВЗ** | сеть ПВЗ (список + пикер), ETA по профилю, слоты, трекинг-рельс доставки | M | e2e пикер/ETA; скрины |
| **E. UGC** | фото в отзывах (media), «полезно», Q&A, verified-buyer бейдж, ответы продавца | M | e2e фото-отзыва; скрины |
| | **F. Продавцы/админка** | M | модерация отзывов, merchant entity, кабинет продавца, фич-флаги, аудит-лог; гейт: admin e2e |
| | **G. Маркетинг** | M | баннеры/каруseli, промо-лендинги, бонусы, premium-light; гейт: скрины |
| **H. AI-ассистент** | по готовому [phase-1 плану](./phase-1-ai-ассистент-план-работ.md), после A–C | L | golden-set eval ≥ бейслайна |

## 4. Принципы (MUI-first, dark-from-day-one)

1. **MUI-first:** страницы — из MUI-компонентов + `sx`; Tailwind — только layout-клей
   (контейнеры/гриды/спейсинг). Цель фазы A: ноль raw-hex и ноль цветовых Tailwind-классов
   (slate/amber/emerald) в `src/` — все цвета через palette-токены.
2. **Dark-from-day-one:** каждый новый компонент сразу в обеих темах; `cssVariables: true`,
   no-FOUC инлайн-скрипт до гидрации; CssBaseline — единственный reset (Tailwind preflight
   отключаем в фазе A: `@import "tailwindcss" source(none)` — конфликт с CssBaseline
   зафиксирован как риск).
3. **Mobile-first:** каждый экран сначала 375px, потом десктоп; нижний таб-бар <900px.
4. **Скелетоны и тосты везде:** loading.tsx per route + Skeleton, Snackbar на каждом действии.
5. **e2e-контракты — регрессионная сеть:** article-карточка, тексты кнопок, плейсхолдеры,
   aria-labels чата сохраняются при рестайле; гейт каждой фазы — e2e 27/27.
6. **OXLint 0/0, tsc, arch ✓** — на каждом гейте фаз.

## 4.1 Фаза A — чек-лист (следующая сессия, код с первого часа)

1. Preflight off: `@import "tailwindcss" source(none)` — CssBaseline единственный reset.
2. theme: `createTheme({ cssVariables: true, colorSchemes: ['light','dark'] })`, dark-палитра,
   переключатель Светлая/Тёмная/Системная в хедере, `<meta color-scheme>` до гидрации.
3. Raw-hex purge: `bg-[#005bff]` (хедер), `#f91155` (ProductCard), slate/amber/emerald
   статус-цвета → palette через sx; Tailwind остаётся на контейнеры/гриды.
4. Inter через next/font + cssVariables, theme.fontFamily → var(--font-inter).
5. MUI Icons повсюду: 💬→ChatIcon, ➤→SendIcon, ★→Rating, + Search/Cart/ReceiptLong/
   Store/Person для таб-бара и хедера.
6. AppBar (position=sticky) + бургер-drawer категорий + BottomNavigation <900px.
7. loading.tsx per route + Skeleton-гриды (home/search — карточный, product — двухколонный,
   cart/orders — списочный, login — карточный).
8. Snackbar-тосты: в корзину, чекаут, отзыв, логин/логаут.
9. Футер с колонками ссылок; красивые пустые состояния; стилизованная 404.
10. Restyle 8 страниц MUI-first (home/search/product/cart/orders/login/admin/not-found).
11. Скрины light/dark/mobile → `docs/screenshots/{dark,mobile}/`; гейт-проверки.

## 5. Порядок: A → B → C → (D–G по приоритету владельца) → H

- **A — следующая сессия, код с первого часа.** B и C — за ней. D–G — по вкусу владельца.
- Каждая фаза закрывается с committed скриншотами (light/dark/mobile) — рекрутер-гейт.
