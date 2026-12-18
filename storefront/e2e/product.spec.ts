import { expect, test } from "@playwright/test";

// Product card page: reached from the catalog, renders the display
// attributes chain (proto ProductAttribute → gateway → page) and reviews.

let productId: string;

test.beforeAll(async ({ request }) => {
  const res = await request.get("http://localhost:8090/api/v1/products?limit=1");
  const body = await res.json();
  productId = body.items[0].id;
});

test("catalog card links to the product page", async ({ page }) => {
  await page.goto("/search");
  await page.waitForLoadState("load");
  await page.getByRole("link", { name: "Подробнее" }).first().click();
  await page.waitForURL(/\/product\//);
  await page.waitForLoadState("load");
  await expect(page.getByRole("heading", { level: 1 })).not.toBeEmpty();
});

test("product page shows artwork, price and characteristics", async ({ page }) => {
  await page.goto(`/product/${productId}`);
  await page.waitForLoadState("load");
  await expect(page.locator("img").first()).toBeVisible();
  await expect(page.getByText("₽").first()).toBeVisible();
  // The seeded products carry taxonomy attributes (Длина/Материал/…).
  await expect(page.getByText("Характеристики")).toBeVisible();
  await expect(page.locator("dl > div").first()).toBeVisible();
});

test("product page shows the review section with seeded reviews", async ({ page }) => {
  await page.goto("/search");
  await page.waitForLoadState("load");
  // HM-BM-001 has seeded reviews; find it through search.
  await page.getByPlaceholder("Найти на Hypermarket").fill("коврики для ванны");
  await page.keyboard.press("Enter");
  await page.getByRole("link", { name: "Подробнее" }).first().click();
  await page.waitForURL(/\/product\//);
  await page.waitForLoadState("load");
  await expect(page.getByText("Отзывы").first()).toBeVisible();
  // Seeded authors render with star lines.
  await expect(page.getByText("Марина").or(page.getByText("Олег")).or(page.getByText("Алина")).first()).toBeVisible();
});

test("product 404 renders the vitrine not-found page", async ({ page, request }) => {
  // The API contract 404s; the SSR page streams (loading.tsx) so the status
  // header may already be 200 before notFound() resolves — the not-found UI
  // is the user-facing contract.
  const api = await request.get(
    "http://localhost:8090/api/v1/products/00000000-0000-0000-0000-000000000000",
  );
  expect(api.status()).toBe(404);
  await page.goto("/product/00000000-0000-0000-0000-000000000000");
  await page.waitForLoadState("load");
  await expect(page.getByText("Страница не найдена")).toBeVisible();
});

test("product page carries SEO metadata and OG image", async ({ page }) => {
  await page.goto(`/product/${productId}`);
  await page.waitForLoadState("load");
  await expect(page).toHaveTitle(/Hypermarket/);
  await expect(page.locator('meta[property="og:title"]')).toHaveCount(1);
  await expect(page.locator('meta[property="og:image"]')).toHaveCount(1);
});

test("add to cart from the product page works", async ({ page }) => {
  await page.goto(`/product/${productId}`);
  await page.waitForLoadState("load");
  // The page also renders the co-ordered grid with its own buttons —
  // the main card's button comes first in the DOM.
  await page.getByRole("button", { name: "В корзину" }).first().click();
  // The main card's button flips to the unique "В корзине ✓" state for
  // ~1.5s (the co-ordered grid keeps the idle label).
  await expect(page.getByRole("button", { name: "В корзине ✓" })).toBeVisible();
});
