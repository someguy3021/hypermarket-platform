# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: cart-checkout.spec.ts >> remove item empties the cart
- Location: e2e\cart-checkout.spec.ts:28:1

# Error details

```
Test timeout of 30000ms exceeded.
```

```
Error: locator.click: Test timeout of 30000ms exceeded.
Call log:
  - waiting for getByRole('button', { name: /Удалить|×/i }).first()

```

# Page snapshot

```yaml
- generic [active] [ref=f1e1]:
  - banner [ref=f1e2]:
    - generic [ref=f1e3]:
      - link "Hypermarket" [ref=f1e4] [cursor=pointer]:
        - /url: /
      - textbox "Найти на Hypermarket" [ref=f1e7]
      - link "Заказы" [ref=f1e8] [cursor=pointer]:
        - /url: /orders
      - link "Корзина" [ref=f1e9] [cursor=pointer]:
        - /url: ""
  - main [ref=f1e10]:
    - generic [ref=f1e11]:
      - heading "Корзина" [level=1] [ref=f1e12]
      - list [ref=f1e13]:
        - listitem [ref=f1e14]:
          - generic [ref=f1e15]: HM-CPU-001
          - generic [ref=f1e16]: × 1
      - button "Оформить заказ" [ref=f1e17]
  - contentinfo [ref=f1e18]: Учебный проект, вдохновлённый публичными материалами Ozon Tech. Все товары и цены — демонстрационные.
  - button "Открыть чат с ассистентом" [ref=f1e19]: 💬
  - alert [ref=f1e20]
```

# Test source

```ts
  1  | import { expect, test } from "@playwright/test";
  2  | 
  3  | // Cart and checkout: guest session flow (X-Session-Id) — the saga runs
  4  | // end-to-end (reserve → pay → paid) on the live stack.
  5  | 
  6  | function newSession(): string {
  7  |   return `pw-${Date.now()}-${Math.floor(Math.random() * 1e6)}`;
  8  | }
  9  | 
  10 | test("cart starts empty with a hint", async ({ page }) => {
  11 |   await page.goto("/cart");
  12 |   await page.evaluate(() => localStorage.removeItem("hm_session_id"));
  13 |   await page.reload();
  14 |   await expect(page.getByText("Пусто")).toBeVisible();
  15 | });
  16 | 
  17 | test("add → cart lists the SKU with quantity", async ({ page }) => {
  18 |   const session = newSession();
  19 |   await page.addInitScript((sid) => localStorage.setItem("hm_session_id", sid), session);
  20 |   await page.goto("/search");
  21 |   await page.getByRole("button", { name: "В корзину" }).first().click();
  22 |   await expect(page.getByRole("button", { name: /В корзине/ })).toBeVisible();
  23 | 
  24 |   await page.goto("/cart");
  25 |   await expect(page.locator("ul li").first()).toBeVisible();
  26 | });
  27 | 
  28 | test("remove item empties the cart", async ({ page }) => {
  29 |   const session = newSession();
  30 |   await page.addInitScript((sid) => localStorage.setItem("hm_session_id", sid), session);
  31 |   await page.goto("/search");
  32 |   await page.getByRole("button", { name: "В корзину" }).first().click();
  33 |   await page.goto("/cart");
  34 |   await expect(page.locator("ul li").first()).toBeVisible();
> 35 |   await page.getByRole("button", { name: /Удалить|×/i }).first().click();
     |                                                                  ^ Error: locator.click: Test timeout of 30000ms exceeded.
  36 |   await expect(page.getByText("Пусто")).toBeVisible();
  37 | });
  38 | 
  39 | test("checkout runs the saga and lands on the order page with Paid status", async ({ page }) => {
  40 |   const session = newSession();
  41 |   await page.addInitScript((sid) => localStorage.setItem("hm_session_id", sid), session);
  42 |   await page.goto("/search");
  43 |   await page.getByRole("button", { name: "В корзину" }).first().click();
  44 |   await page.goto("/cart");
  45 |   await page.getByRole("button", { name: "Оформить заказ" }).click();
  46 | 
  47 |   // The saga is synchronous through payments — the order page settles paid.
  48 |   await page.waitForURL(/\/orders\//, { timeout: 20_000 });
  49 |   await expect(page.getByText(/Оплачен|Зарезервирован|В обработке/)).toBeVisible();
  50 |   await expect(page.getByText("Состав заказа")).toBeVisible();
  51 |   await expect(page.getByText("Итого")).toBeVisible();
  52 | });
  53 | 
  54 | test("order page 404s gracefully for an unknown id", async ({ page }) => {
  55 |   const res = await page.goto("/orders/00000000-0000-0000-0000-000000000000");
  56 |   expect(res?.status()).toBe(404);
  57 |   await expect(page.getByText("Заказ не найден")).toBeVisible();
  58 | });
  59 | 
```