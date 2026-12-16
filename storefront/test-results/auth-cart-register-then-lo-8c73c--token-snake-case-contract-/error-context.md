# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: auth-cart.spec.ts >> register then login stores the access token (snake_case contract)
- Location: e2e\auth-cart.spec.ts:23:1

# Error details

```
Test timeout of 30000ms exceeded.
```

```
Error: locator.click: Test timeout of 30000ms exceeded.
Call log:
  - waiting for getByRole('button', { name: 'У меня уже есть аккаунт' })

```

# Page snapshot

```yaml
- generic [ref=e1]:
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
      - heading "Вход" [level=1] [ref=e12]
      - textbox "Имя пользователя" [ref=e13]: pw-1797424706763-136495
      - textbox "Пароль (8+ символов)" [ref=e14]: password123
      - button "Войти" [active] [ref=e15]
      - button "Создать новый аккаунт" [ref=e16]
      - paragraph [ref=e17]: Аккаунт создан (bca1492c). Теперь войдите.
  - contentinfo [ref=e18]: Учебный проект, вдохновлённый публичными материалами Ozon Tech. Все товары и цены — демонстрационные.
  - button "Открыть чат с ассистентом" [ref=e19]: 💬
  - alert [ref=e20]
```

# Test source

```ts
  1   | import { expect, test } from "@playwright/test";
  2   | 
  3   | // Sign-in, cart ownership and the guest→user merge — the regression behind
  4   | // the TokenPair json-tags fix and the MergeCart RPC. Every test gets its
  5   | // own username; guest carts are unique sessions, so tests never collide.
  6   | 
  7   | const GATEWAY = "http://localhost:8090";
  8   | 
  9   | function newUser(): string {
  10  |   return `pw-${Date.now()}-${Math.floor(Math.random() * 1e6)}`;
  11  | }
  12  | 
  13  | async function register(page: import("@playwright/test").Page, username: string) {
  14  |   await page.goto("/login");
  15  |   // Toggle to the register mode first: the submit button re-labels itself.
  16  |   await page.getByRole("button", { name: "Создать новый аккаунт" }).click();
  17  |   await page.getByPlaceholder("Имя пользователя").fill(username);
  18  |   await page.getByPlaceholder("Пароль (8+ символов)").fill("password123");
  19  |   await page.getByRole("button", { name: "Создать аккаунт" }).click();
  20  |   await expect(page.getByText(/Аккаунт создан/)).toBeVisible();
  21  | }
  22  | 
  23  | test("register then login stores the access token (snake_case contract)", async ({ page }) => {
  24  |   const user = newUser();
  25  |   await register(page, user);
  26  |   // Return to the login mode and sign in.
> 27  |   await page.getByRole("button", { name: "У меня уже есть аккаунт" }).click();
      |                                                                       ^ Error: locator.click: Test timeout of 30000ms exceeded.
  28  |   await page.getByRole("button", { name: "Войти", exact: true }).click();
  29  |   await expect(page.getByText(/Вход выполнен/)).toBeVisible();
  30  | 
  31  |   const token = await page.evaluate(() => localStorage.getItem("hm_access"));
  32  |   expect(token).toBeTruthy();
  33  |   // A JWT has three dot-separated base64url segments.
  34  |   expect(token!.split(".")).toHaveLength(3);
  35  | });
  36  | 
  37  | test("login with wrong password surfaces the error", async ({ page }) => {
  38  |   const user = newUser();
  39  |   await register(page, user);
  40  |   await page.getByPlaceholder("Имя пользователя").fill(user);
  41  |   await page.getByPlaceholder("Пароль (8+ символов)").fill("wrong-password");
  42  |   await page.getByRole("button", { name: "Войти", exact: true }).click();
  43  |   await expect(page.getByText(/Вход выполнен/)).not.toBeVisible();
  44  | });
  45  | 
  46  | test("sign-in merges the guest cart into the user cart", async ({ page }) => {
  47  |   const user = newUser();
  48  |   await register(page, user);
  49  | 
  50  |   // Guest session: one item added BEFORE sign-in.
  51  |   await page.addInitScript(() => {
  52  |     localStorage.removeItem("hm_access");
  53  |   });
  54  |   await page.goto("/search");
  55  |   await page.getByRole("button", { name: "В корзину" }).first().click();
  56  |   await expect(page.getByRole("button", { name: /В корзине/ })).toBeVisible();
  57  | 
  58  |   // Sign-in fires the merge (the login page posts /cart/merge).
  59  |   await page.goto("/login");
  60  |   await page.getByPlaceholder("Имя пользователя").fill(user);
  61  |   await page.getByPlaceholder("Пароль (8+ символов)").fill("password123");
  62  |   // Return to the login mode and sign in.
  63  |   await page.getByRole("button", { name: "У меня уже есть аккаунт" }).click();
  64  |   await page.getByRole("button", { name: "Войти", exact: true }).click();
  65  |   await expect(page.getByText(/Вход выполнен/)).toBeVisible();
  66  | 
  67  |   // The user cart now owns the former guest item: cart API with the token.
  68  |   const token = await page.evaluate(() => localStorage.getItem("hm_access"));
  69  |   const res = await page.request.get(`${GATEWAY}/api/v1/cart`, {
  70  |     headers: { Authorization: `Bearer ${token}` },
  71  |   });
  72  |   const cart = await res.json();
  73  |   expect(cart.items.length).toBeGreaterThan(0);
  74  | });
  75  | 
  76  | test("order history lists the just-checked-out order", async ({ page }) => {
  77  |   const user = newUser();
  78  |   await register(page, user);
  79  | 
  80  |   // Signed-in checkout: the JWT makes the order owned.
  81  |   await page.goto("/search");
  82  |   await page.getByRole("button", { name: "В корзину" }).first().click();
  83  |   await page.goto("/cart");
  84  |   await page.getByRole("button", { name: "Оформить заказ" }).click();
  85  |   await page.waitForURL(/\/orders\//, { timeout: 20_000 });
  86  | 
  87  |   await page.goto("/orders");
  88  |   await expect(page.getByRole("heading", { name: "Мои заказы" })).toBeVisible();
  89  |   await expect(page.locator("ul li").first()).toBeVisible();
  90  |   // Rows link into the order page and carry a status chip.
  91  |   await expect(page.locator("ul li a").first()).toBeVisible();
  92  | });
  93  | 
  94  | test("order history without a token prompts sign-in", async ({ page }) => {
  95  |   await page.goto("/orders");
  96  |   await page.evaluate(() => localStorage.removeItem("hm_access"));
  97  |   await page.reload();
  98  |   await expect(page.getByText(/История заказов доступна после входа/)).toBeVisible();
  99  |   await expect(page.getByRole("link", { name: "Войти" })).toBeVisible();
  100 | });
  101 | 
```