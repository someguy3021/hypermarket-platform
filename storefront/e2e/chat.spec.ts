import { expect, test } from "@playwright/test";

// AI consultant (roadmap E4): the floating chat opens, sends a query and
// streams an answer. Without an LLM upstream the assistant degrades to the
// fast tier (catalog search) — any assistant text is a pass.
test("assistant chat answers through the degraded tier", async ({ page }) => {
  await page.goto("/");
  await page.waitForLoadState("networkidle");
  await page.getByRole("button", { name: "Открыть чат с ассистентом" }).click();
  await page.getByPlaceholder("Спросите что-нибудь…").fill("найди коврик для ванны");
  await page.keyboard.press("Enter");
  // The tier notice or a text delta — both prove the SSE pipeline works.
  await expect(
    page.getByText(/Ассистент|коврик|не нашлось|Здравствуйте|По запросу/).nth(1),
  ).toBeVisible({ timeout: 20_000 });
});
