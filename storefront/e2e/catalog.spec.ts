import { expect, test } from "@playwright/test";

// Catalog and search: the storefront reads the live compose stack — data
// assertions use seeded SKUs, not exact counts.

test("home page renders the storefront shell", async ({ page }) => {
  await page.goto("/");
  await page.waitForLoadState("networkidle");
  await expect(page).toHaveTitle(/Hypermarket/);
  // The footer repeats these links — scope to the app bar (banner).
  await expect(page.getByRole("banner").getByRole("link", { name: "Корзина" })).toBeVisible();
  await expect(page.getByRole("banner").getByRole("link", { name: "Заказы" })).toBeVisible();
  await expect(page.getByPlaceholder("Найти на Hypermarket")).toBeVisible();
});

test("catalog grid shows product cards with images and prices", async ({ page }) => {
  await page.goto("/");
  await page.waitForLoadState("networkidle");
  const cards = page.locator("article");
  await expect(cards.first()).toBeVisible();
  // Every card carries an artwork image and a price in rubles.
  const first = cards.first();
  await expect(first.locator("img").first()).toBeVisible();
  await expect(first.getByText(/₽/)).toBeVisible();
});

test("search by product words returns results with facets", async ({ page }) => {
  await page.goto("/search");
  await page.waitForLoadState("networkidle");
  await page.getByPlaceholder("Найти на Hypermarket").fill("коврики для ванны");
  await page.keyboard.press("Enter");
  await page.waitForURL(/\/search\?q=/);

  // The seeded bath mats are there.
  await expect(page.getByText("AquaStep").first()).toBeVisible();
  // Facets section renders (OR-search + attribute facets chain).
  await expect(page.getByText("Может, вы искали").or(page.getByText("Результаты поиска"))).toBeVisible();
});

test("search with conversational filler still finds products (OR-binding)", async ({ page }) => {
  // The regression behind the OR-search fix: filler words must not break it.
  await page.goto("/search?q=" + encodeURIComponent("какие есть в продаже коврики для ванны"));
  await page.waitForLoadState("networkidle");
  await expect(page.getByText("AquaStep").first()).toBeVisible();
});

test("empty search state offers category hints", async ({ page }) => {
  await page.goto("/search?q=" + encodeURIComponent("жвачка для принтеров xyzzy"));
  await page.waitForLoadState("networkidle");
  await expect(page.getByText("ничего не нашлось")).toBeVisible();
  await expect(page.getByText("Может, вы искали")).toBeVisible();
  const chips = page.locator("a", { hasText: "Наушники" });
  await expect(chips.first()).toBeVisible();
});

test("category chip re-runs the search", async ({ page }) => {
  await page.goto("/search?q=" + encodeURIComponent("жвачка для принтеров xyzzy"));
  await page.waitForLoadState("networkidle");
  // Click the hint chip (not the identically-named sidebar category): the
  // chips live right after the "Может, вы искали" marker.
  await page.getByText("Может, вы искали").waitFor();
  await page.locator("a[href='/search?q=%D0%9D%D0%B0%D1%83%D1%88%D0%BD%D0%B8%D0%BA%D0%B8']").first().click();
  await page.waitForURL(/q=%D0%9D%D0%B0%D1%83%D1%88%D0%BD%D0%B8%D0%BA%D0%B8/);
  // The OR-binding keeps title matches; the grid must render something.
  await expect(page.locator("article").first()).toBeVisible({ timeout: 15_000 });
});

test("keyset pagination shows more products without duplicates", async ({ page, request }) => {
  // UI check: the storefront exposes the "Показать ещё" cursor link.
  await page.goto("/search");
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("link", { name: "Показать ещё" })).toBeVisible();

  // API walk: the keyset must return every row exactly once.
  const ids: string[] = [];
  let cursor: string | undefined;
  for (let i = 0; i < 6; i++) {
    const url = new URL("http://localhost:8090/api/v1/products");
    url.searchParams.set("limit", "24");
    if (cursor) url.searchParams.set("cursor", cursor);
    const res = await request.get(url.toString());
    const body = await res.json();
    ids.push(...body.items.map((p: { id: string }) => p.id));
    cursor = body.next_cursor;
    if (!cursor) break;
  }
  expect(ids.length).toBeGreaterThan(2);
  expect(new Set(ids).size).toBe(ids.length); // keyset must not repeat rows
});
