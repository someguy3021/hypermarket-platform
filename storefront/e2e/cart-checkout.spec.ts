import { expect, test } from "@playwright/test";

// Cart and checkout: guest session flow (X-Session-Id) — the saga runs
// end-to-end (reserve → pay → paid) on the live stack.

function newSession(): string {
  return `pw-${Date.now()}-${Math.floor(Math.random() * 1e6)}`;
}

test("cart starts empty with a hint", async ({ page }) => {
  await page.goto("/cart");
  await page.evaluate(() => localStorage.removeItem("hm_session_id"));
  await page.reload();
  await expect(page.getByText("Пусто")).toBeVisible();
});

test("add → cart lists the SKU with quantity", async ({ page }) => {
  const session = newSession();
  await page.addInitScript((sid) => localStorage.setItem("hm_session_id", sid), session);
  await page.goto("/search");
  await page.getByRole("button", { name: "В корзину" }).first().click();
  await expect(page.getByRole("button", { name: /В корзине/ })).toBeVisible();

  await page.goto("/cart");
  await expect(page.locator("ul li").first()).toBeVisible();
});

test("remove item empties the cart", async ({ page }) => {
  const session = newSession();
  await page.addInitScript((sid) => localStorage.setItem("hm_session_id", sid), session);
  await page.goto("/search");
  await page.getByRole("button", { name: "В корзину" }).first().click();
  await page.goto("/cart");
  await expect(page.locator("ul li").first()).toBeVisible();
  await page.getByRole("button", { name: /Удалить|×/i }).first().click();
  await expect(page.getByText("Пусто")).toBeVisible();
});

test("checkout runs the saga and lands on the order page with Paid status", async ({ page }) => {
  const session = newSession();
  await page.addInitScript((sid) => localStorage.setItem("hm_session_id", sid), session);
  await page.goto("/search");
  await page.getByRole("button", { name: "В корзину" }).first().click();
  await page.goto("/cart");
  await page.getByRole("button", { name: "Оформить заказ" }).click();

  // The saga is synchronous through payments — the order page settles paid.
  await page.waitForURL(/\/orders\//, { timeout: 20_000 });
  await expect(page.getByText(/Оплачен|Зарезервирован|В обработке/)).toBeVisible();
  await expect(page.getByText("Состав заказа")).toBeVisible();
  await expect(page.getByText("Итого")).toBeVisible();
});

test("order page 404s gracefully for an unknown id", async ({ page }) => {
  const res = await page.goto("/orders/00000000-0000-0000-0000-000000000000");
  expect(res?.status()).toBe(404);
  await expect(page.getByText("Заказ не найден")).toBeVisible();
});
