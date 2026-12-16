# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: catalog.spec.ts >> category chip re-runs the search
- Location: e2e\catalog.spec.ts:50:1

# Error details

```
Test timeout of 30000ms exceeded.
```

```
Error: locator.click: Test timeout of 30000ms exceeded.
Call log:
  - waiting for getByRole('link', { name: 'Наушники' }).first()

```

# Page snapshot

```yaml
- generic [active] [ref=e1]:
  - banner [ref=e2]:
    - generic [ref=e3]:
      - link "Hypermarket" [ref=e4] [cursor=pointer]:
        - /url: /
      - textbox "Найти на Hypermarket" [ref=e7]
      - link "Заказы" [ref=e8] [cursor=pointer]:
        - /url: /orders
      - link "Корзина" [ref=e9] [cursor=pointer]:
        - /url: /cart
  - main [ref=e10]:
    - generic [ref=e11]:
      - generic [ref=e12]:
        - 'heading "Результаты поиска: «жвачка для принтеров xyzzy»" [level=1] [ref=e13]'
        - paragraph [ref=e14]: Найдено 0 товаров
      - generic [ref=e15]:
        - complementary [ref=e16]
        - generic [ref=e18]:
          - paragraph [ref=e19]: По запросу ничего не нашлось. Попробуйте изменить запрос или сбросить фильтры.
          - paragraph [ref=e20]: "Может, вы искали:"
  - contentinfo [ref=e21]: Учебный проект, вдохновлённый публичными материалами Ozon Tech. Все товары и цены — демонстрационные.
  - button "Открыть чат с ассистентом" [ref=e22]: 💬
  - alert [ref=e23]
```

# Test source

```ts
  1  | import { expect, test } from "@playwright/test";
  2  | 
  3  | // Catalog and search: the storefront reads the live compose stack — data
  4  | // assertions use seeded SKUs, not exact counts.
  5  | 
  6  | test("home page renders the storefront shell", async ({ page }) => {
  7  |   await page.goto("/");
  8  |   await expect(page).toHaveTitle(/Hypermarket/);
  9  |   await expect(page.getByRole("link", { name: "Корзина" })).toBeVisible();
  10 |   await expect(page.getByRole("link", { name: "Заказы" })).toBeVisible();
  11 |   await expect(page.getByPlaceholder("Найти на Hypermarket")).toBeVisible();
  12 | });
  13 | 
  14 | test("catalog grid shows product cards with images and prices", async ({ page }) => {
  15 |   await page.goto("/");
  16 |   const cards = page.locator("article");
  17 |   await expect(cards.first()).toBeVisible();
  18 |   // Every card carries an artwork image and a price in rubles.
  19 |   const first = cards.first();
  20 |   await expect(first.locator("img").first()).toBeVisible();
  21 |   await expect(first.getByText(/₽/)).toBeVisible();
  22 | });
  23 | 
  24 | test("search by product words returns results with facets", async ({ page }) => {
  25 |   await page.goto("/search");
  26 |   await page.getByPlaceholder("Найти на Hypermarket").fill("коврики для ванны");
  27 |   await page.keyboard.press("Enter");
  28 |   await page.waitForURL(/\/search\?q=/);
  29 | 
  30 |   // The seeded bath mats are there.
  31 |   await expect(page.getByText("AquaStep").first()).toBeVisible();
  32 |   // Facets section renders (OR-search + attribute facets chain).
  33 |   await expect(page.getByText("Может, вы искали").or(page.getByText("Результаты поиска"))).toBeVisible();
  34 | });
  35 | 
  36 | test("search with conversational filler still finds products (OR-binding)", async ({ page }) => {
  37 |   // The regression behind the OR-search fix: filler words must not break it.
  38 |   await page.goto("/search?q=" + encodeURIComponent("какие есть в продаже коврики для ванны"));
  39 |   await expect(page.getByText("AquaStep").first()).toBeVisible();
  40 | });
  41 | 
  42 | test("empty search state offers category hints", async ({ page }) => {
  43 |   await page.goto("/search?q=" + encodeURIComponent("жвачка для принтеров xyzzy"));
  44 |   await expect(page.getByText("ничего не нашлось")).toBeVisible();
  45 |   await expect(page.getByText("Может, вы искали")).toBeVisible();
  46 |   const chips = page.locator("a", { hasText: "Наушники" });
  47 |   await expect(chips.first()).toBeVisible();
  48 | });
  49 | 
  50 | test("category chip re-runs the search", async ({ page }) => {
  51 |   await page.goto("/search?q=" + encodeURIComponent("жвачка для принтеров xyzzy"));
> 52 |   await page.getByRole("link", { name: "Наушники" }).first().click();
     |                                                              ^ Error: locator.click: Test timeout of 30000ms exceeded.
  53 |   await page.waitForURL(/q=/);
  54 |   await expect(page.locator("article").first()).toBeVisible();
  55 | });
  56 | 
  57 | test("keyset pagination shows more products without duplicates", async ({ page }) => {
  58 |   await page.goto("/search");
  59 |   const more = page.getByRole("link", { name: "Показать ещё" });
  60 |   await expect(more).toBeVisible();
  61 | 
  62 |   const skus: string[] = [];
  63 |   for (let pageIdx = 0; pageIdx < 2; pageIdx++) {
  64 |     for (const sku of await page.locator("article p.font-mono").allInnerTexts()) {
  65 |       skus.push(sku);
  66 |     }
  67 |     if ((await more.count()) === 0) break;
  68 |     await more.click();
  69 |     await page.waitForLoadState("networkidle");
  70 |     const moreAfter = page.getByRole("link", { name: "Показать ещё" });
  71 |     if ((await moreAfter.count()) === 0) break;
  72 |   }
  73 |   expect(skus.length).toBeGreaterThan(2);
  74 |   expect(new Set(skus).size).toBe(skus.length); // keyset must not repeat rows
  75 | });
  76 | 
```