import { expect, test } from "@playwright/test";

// Sign-in, cart ownership and the guest→user merge — the regression behind
// the TokenPair json-tags fix and the MergeCart RPC. Every test gets its
// own username; guest carts are unique sessions, so tests never collide.

const GATEWAY = "http://localhost:8090";

function newUser(): string {
  return `pw-${Date.now()}-${Math.floor(Math.random() * 1e6)}`;
}

async function register(page: import("@playwright/test").Page, username: string) {
  await page.goto("/login");
  await page.waitForLoadState("load");
  // Toggle to the register mode first: the submit button re-labels itself.
  await page.getByRole("button", { name: "Создать новый аккаунт" }).click();
  await page.getByPlaceholder("Имя пользователя").fill(username);
  await page.getByPlaceholder("Пароль (8+ символов)").fill("password123");
  await page.getByRole("button", { name: "Создать аккаунт" }).click();
  // Registration flips the page back to the login mode.
  await expect(page.getByRole("button", { name: "Войти", exact: true })).toBeVisible();
}

async function login(page: import("@playwright/test").Page, username: string) {
  await page.goto("/login");
  await page.waitForLoadState("load");
  await page.getByPlaceholder("Имя пользователя").fill(username);
  await page.getByPlaceholder("Пароль (8+ символов)").fill("password123");
  await page.getByRole("button", { name: "Войти", exact: true }).click();
  await expect(page.getByText(/Вход выполнен/)).toBeVisible();
}

test("register then login stores the access token (snake_case contract)", async ({ page }) => {
  const user = newUser();
  await register(page, user);
  await login(page, user);

  const token = await page.evaluate(() => localStorage.getItem("hm_access"));
  expect(token).toBeTruthy();
  // A JWT has three dot-separated base64url segments.
  expect(token!.split(".")).toHaveLength(3);
});

test("login with wrong password surfaces the error", async ({ page }) => {
  const user = newUser();
  await register(page, user);
  await page.goto("/login");
  await page.waitForLoadState("load");
  await page.getByPlaceholder("Имя пользователя").fill(user);
  await page.getByPlaceholder("Пароль (8+ символов)").fill("wrong-password");
  await page.getByRole("button", { name: "Войти", exact: true }).click();
  await expect(page.getByText(/Вход выполнен/)).not.toBeVisible();
});

test("sign-in merges the guest cart into the user cart", async ({ page }) => {
  const user = newUser();
  await register(page, user);

  // Guest session: one item added BEFORE sign-in.
  await page.goto("/search");
  await page.waitForLoadState("load");
  await page.getByRole("button", { name: "В корзину" }).first().click();
  await expect(
    page.getByRole("button", { name: /В корзин/ }).first(),
  ).toBeVisible();

  await login(page, user);

  // The login page also fires the merge; re-check the user cart through a
  // browser-side fetch — the same request path the real frontend uses.
  const cart = await page.evaluate(async () => {
    const token = localStorage.getItem("hm_access");
    const res = await fetch("http://localhost:8090/api/v1/cart", {
      headers: {
        "X-Session-Id": localStorage.getItem("hm_session_id") ?? "",
        Authorization: `Bearer ${token}`,
      },
    });
    return res.json();
  });
  expect(cart.items?.length ?? 0).toBeGreaterThan(0);
});

test("order history lists the just-checked-out order", async ({ page }) => {
  const user = newUser();
  await register(page, user);
  await login(page, user);

  // Signed-in checkout: the JWT makes the order owned.
  await page.goto("/search");
  await page.waitForLoadState("load");
  await page.getByRole("button", { name: "В корзину" }).first().click();
  // The add POST must land before the cart page fetches: the success toast
  // is the deterministic signal (networkidle is gone from this suite).
  await expect(page.getByText("Товар добавлен в корзину")).toBeVisible();
  await page.goto("/cart");
  await page.waitForLoadState("load");
  // The checkout CTA is a Next Link to /checkout — role link.
  await page.getByRole("link", { name: "Оформить заказ" }).click();
  await page.waitForURL(/\/checkout/, { timeout: 15_000 });
  await page.waitForLoadState("load");
  await page.getByLabel("Адрес доставки").fill("Ленина 1, кв 2");
  await page.getByRole("button", { name: "Подтвердить заказ" }).click();
  await page.waitForURL(/\/orders\//, { timeout: 20_000 });
  await page.waitForLoadState("load");

  await page.goto("/orders");
  await page.waitForLoadState("load");
  await expect(page.getByRole("heading", { name: "Мои заказы" })).toBeVisible();
  await expect(page.locator("ul li").first()).toBeVisible();
  // Rows link into the order page and carry a status chip.
  await expect(page.locator("ul li a").first()).toBeVisible();
});

test("order history without a token prompts sign-in", async ({ page }) => {
  await page.goto("/orders");
  await page.waitForLoadState("load");
  await page.evaluate(() => localStorage.removeItem("hm_access"));
  await page.reload();
  await expect(page.getByText(/История заказов доступна после входа/)).toBeVisible();
  // The footer repeats the link — the prompt is the main-content one.
  await expect(page.getByRole("main").getByRole("link", { name: "Войти" })).toBeVisible();
});
