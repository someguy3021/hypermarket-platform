import { expect, test } from "@playwright/test";

// SEO surface: sitemap, robots, per-page metadata and OG tags.

test("robots.txt disallows session surfaces and names the sitemap", async ({ request }) => {
  const res = await request.get("http://localhost:3000/robots.txt");
  expect(res.status()).toBe(200);
  const body = await res.text();
  expect(body).toContain("Disallow: /admin");
  expect(body).toContain("Disallow: /cart");
  expect(body).toContain("Sitemap:");
});

test("sitemap.xml lists the storefront entry points", async ({ request }) => {
  const res = await request.get("http://localhost:3000/sitemap.xml");
  expect(res.status()).toBe(200);
  const body = await res.text();
  expect(body).toContain("/search");
  expect(body).toContain("localhost:3000");
});

test("home page carries base metadata and OG", async ({ page }) => {
  await page.goto("/");
  await page.waitForLoadState("networkidle");
  await expect(page).toHaveTitle(/Hypermarket/);
  await expect(page.locator('meta[property="og:site_name"]')).toHaveCount(1);
  await expect(page.locator('meta[property="og:locale"]')).toHaveCount(1);
});

test("search page title reflects the query (generateMetadata)", async ({ page }) => {
  await page.goto("/search?q=" + encodeURIComponent("коврики для ванны"));
  await page.waitForLoadState("networkidle");
  await expect(page).toHaveTitle(/коврики для ванны/);
});
