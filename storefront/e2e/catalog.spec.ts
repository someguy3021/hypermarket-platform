import { expect, test } from "@playwright/test";

// Catalog and search: the storefront reads the live compose stack — data
// assertions use seeded SKUs, not exact counts.

test("home page renders the storefront shell", async ({ page }) => {
  await page.goto("/");
  await expect(page).toHaveTitle(/Hypermarket/);
  await expect(page.getByRole("link", { name: "Корзина" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Заказы" })).toBeVisible();
  await expect(page.getByPlaceholder("Найти на Hypermarket")).toBeVisible();
});

test("catalog grid shows product cards with images and prices", async ({ page }) => {
  await page.goto("/");
  const cards = page.locator("article");
  await expect(cards.first()).toBeVisible();
  // Every card carries an artwork image and a price in rubles.
  const first = cards.first();
  await expect(first.locator("img").first()).toBeVisible();
  await expect(first.getByText(/₽/)).toBeVisible();
});

test("search by product words returns results with facets", async ({ page }) => {
  await page.goto("/search");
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
  await expect(page.getByText("AquaStep").first()).toBeVisible();
});

test("empty search state offers category hints", async ({ page }) => {
  await page.goto("/search?q=" + encodeURIComponent("жвачка для принтеров xyzzy"));
  await expect(page.getByText("ничего не нашлось")).toBeVisible();
  await expect(page.getByText("Может, вы искали")).toBeVisible();
  const chips = page.locator("a", { hasText: "Наушники" });
  await expect(chips.first()).toBeVisible();
});

test("category chip re-runs the search", async ({ page }) => {
  await page.goto("/search?q=" + encodeURIComponent("жвачка для принтеров xyzzy"));
  await page.getByRole("link", { name: "Наушники" }).first().click();
  await page.waitForURL(/q=/);
  await expect(page.locator("article").first()).toBeVisible();
});

test("keyset pagination shows more products without duplicates", async ({ page }) => {
  await page.goto("/search");
  const more = page.getByRole("link", { name: "Показать ещё" });
  await expect(more).toBeVisible();

  const skus: string[] = [];
  for (let pageIdx = 0; pageIdx < 2; pageIdx++) {
    for (const sku of await page.locator("article p.font-mono").allInnerTexts()) {
      skus.push(sku);
    }
    if ((await more.count()) === 0) break;
    await more.click();
    await page.waitForLoadState("networkidle");
    const moreAfter = page.getByRole("link", { name: "Показать ещё" });
    if ((await moreAfter.count()) === 0) break;
  }
  expect(skus.length).toBeGreaterThan(2);
  expect(new Set(skus).size).toBe(skus.length); // keyset must not repeat rows
});
