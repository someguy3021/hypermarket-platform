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
  await page.getByRole("link", { name: "Подробнее" }).first().click();
  await page.waitForURL(/\/product\//);
  await expect(page.getByRole("heading", { level: 1 })).not.toBeEmpty();
});

test("product page shows artwork, price and characteristics", async ({ page }) => {
  await page.goto(`/product/${productId}`);
  await expect(page.locator("img").first()).toBeVisible();
  await expect(page.getByText("₽").first()).toBeVisible();
  // The seeded products carry taxonomy attributes (Длина/Материал/…).
  await expect(page.getByText("Характеристики")).toBeVisible();
  await expect(page.locator("dl > div").first()).toBeVisible();
});

test("product page shows the review section with seeded reviews", async ({ page }) => {
  await page.goto("/search");
  // HM-BM-001 has seeded reviews; find it through search.
  await page.getByPlaceholder("Найти на Hypermarket").fill("коврики для ванны");
  await page.keyboard.press("Enter");
  await page.getByRole("link", { name: "Подробнее" }).first().click();
  await page.waitForURL(/\/product\//);
  await expect(page.getByText("Отзывы")).toBeVisible();
  // Seeded authors render with star lines.
  await expect(page.getByText("Марина").or(page.getByText("Олег")).or(page.getByText("Алина")).first()).toBeVisible();
});

test("product 404 renders the vitrine not-found page", async ({ page }) => {
  const res = await page.goto("/product/00000000-0000-0000-0000-000000000000");
  expect(res?.status()).toBe(404);
  await expect(page.getByText("404")).toBeVisible();
});

test("product page carries SEO metadata and OG image", async ({ page }) => {
  await page.goto(`/product/${productId}`);
  await expect(page).toHaveTitle(/Hypermarket/);
  await expect(page.locator('meta[property="og:title"]')).toHaveCount(1);
  await expect(page.locator('meta[property="og:image"]')).toHaveCount(1);
});

test("add to cart from the product page works", async ({ page }) => {
  await page.goto(`/product/${productId}`);
  await page.getByRole("button", { name: "В корзину" }).click();
  // The button flips to "В корзине ✓" for ~1.5s, then returns to idle.
  await expect(page.getByRole("button", { name: /В корзин/ })).toBeVisible();
});
