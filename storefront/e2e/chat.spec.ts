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
  // The round-trip must produce a real assistant answer (catalog search
  // results or the empty-result line). The greeting alone is NOT a pass —
  // a broken proxy dies with the "Не удалось связаться" toast.
  await expect(
    page.getByText(/AquaStep|Коврик|коврик|ничего не нашлось|подобр|нашёл/i).last(),
  ).toBeVisible({ timeout: 20_000 });
  await expect(page.getByText("Не удалось связаться")).toHaveCount(0);
});
