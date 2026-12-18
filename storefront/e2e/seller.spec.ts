import { expect, test, type Page } from "@playwright/test";

// Seller platform e2e (S2–S7) against the LIVE compose stack: the cabinet
// guard, the products page with the boost control, ads, finance and the
// Q&A surface. Demo login: seller / password123.

async function login(page: Page, username: string, password: string) {
  // The storefront stores the JWT + role in localStorage; the login page
  // posts through the same API the cabinet reads back. The form labels are
  // «Имя пользователя» / «Пароль».
  await page.goto("/login");
  // A stale token (any previous login) would make the readiness check
  // below resolve before the POST lands — clear it first.
  await page.evaluate(() => localStorage.clear());
  await page.getByLabel("Имя пользователя").fill(username);
  await page.getByLabel("Пароль").fill(password);
  await page.getByRole("button", { name: /Войти/i }).click();
  // networkidle never settles (the chat widget keeps polling) — wait for
  // the token instead: its presence is exactly what the guard reads.
  await page.waitForFunction(() => Boolean(localStorage.getItem("hm_access")));
}

test("seller cabinet is gated: anonymous sees the guard", async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.removeItem("hm_access");
    localStorage.removeItem("hm_role");
  });
  await page.goto("/seller");
  await expect(page.getByText("Нужен вход с ролью продавца")).toBeVisible();
});

test("seller signs in and sees the cabinet dashboard", async ({ page }) => {
  await login(page, "seller", "password123");
  await page.goto("/seller");
  await expect(page.getByText("КАБИНЕТ ПРОДАВЦА")).toBeVisible();
  // The cabinet sidebar (scoped: header/footer repeat some names).
  const sidebar = page.getByRole("list");
  for (const item of ["Дашборд", "Заказы", "Товары", "Финансы", "Реклама", "Отзывы", "Q&A"]) {
    await expect(sidebar.getByRole("link", { name: item })).toBeVisible();
  }
});

test("products page lists cards with the boost control", async ({ page }) => {
  await login(page, "seller", "password123");
  await page.goto("/seller/products");
  const rows = page.getByRole("listitem");
  await expect(rows.first()).toBeVisible();
  // HM-CPU-001 is boosted by the seed migration: the row shows the active
  // state; other rows offer the one-click promotion.
  await expect(page.getByText(/В топ/).first()).toBeVisible();
});

test("finance page renders totals and the CSV export control", async ({ page }) => {
  await login(page, "seller", "password123");
  await page.goto("/seller/finance");
  // Case-insensitive text matches the table headers too — take the cards.
  await expect(page.getByText("ОБОРОТ (ОПЛАЧЕНО)").first()).toBeVisible();
  await expect(page.getByText("КОМИССИЯ ПЛАТФОРМЫ").first()).toBeVisible();
  await expect(page.getByText("К ВЫПЛАТЕ").first()).toBeVisible();
  // The settled lines table names the platform tariff.
  await expect(page.getByText(/15%/).first()).toBeVisible();
  await expect(page.getByRole("button", { name: /Экспорт CSV/i })).toBeVisible();
});

test("ads page creates a banner that lands in the home carousel", async ({ page }) => {
  const title = `E2E баннер ${Date.now()}`;
  await login(page, "seller", "password123");
  await page.goto("/seller/ads");
  await page.getByPlaceholder("Заголовок", { exact: false }).or(page.getByLabel("Заголовок")).first().fill(title);
  await page.getByRole("button", { name: /Запустить/i }).click();
  // The new slot appears with zeroed counters and the active state.
  await expect(page.getByText(title)).toBeVisible();

  // The banner lands in the PUBLIC carousel feed — the storefront home
  // fetches this exact list (the slide is only attached while active, so
  // the feed is the stable assertion).
  const feed = await page.request.get("http://localhost:8090/api/v1/banners?limit=10");
  const body = (await feed.json()) as { banners?: { title: string }[] };
  expect((body.banners ?? []).some((b) => b.title === title)).toBe(true);
});

test("Q&A: buyer question and seller answer are public on the card", async ({ page }) => {
  const question = `Подойдёт ли для стрима? (${Date.now()})`;

  // The buyer asks on the product card.
  await login(page, "demo", "password123");
  await page.goto("/product/processor-astral-r7-8-yader-am5-794d59d0-c869-4252-8bd1-f553e86daf0b");
  await page.getByPlaceholder(/Задайте вопрос/i).last().fill(question);
  await page.getByRole("button", { name: /Спросить/i }).last().click();
  await expect(page.getByText(question).first()).toBeVisible();

  // The seller answers in the cabinet: the login overwrites the stored
  // token/role, no logout dance needed.
  await login(page, "seller", "password123");
  await page.goto("/seller/questions");
  const row = page.locator("li", { hasText: question }).first();
  await expect(row).toBeVisible();
  await row.getByPlaceholder(/Ответ от лица магазина/i).fill("Да, 8 ядер хватит для стрима.");
  await row.getByRole("button", { name: /Ответить/i }).click();
  await expect(row.getByText("Ваш ответ")).toBeVisible();

  // The answer is public on the product card again.
  await page.goto("/product/processor-astral-r7-8-yader-am5-794d59d0-c869-4252-8bd1-f553e86daf0b");
  await expect(page.getByText("Да, 8 ядер хватит для стрима.").first()).toBeVisible();
});
