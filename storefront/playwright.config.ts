// Playwright e2e: runs against the LIVE compose stack (storefront :3000,
// gateway :8090) — no webServer spin-up. The stack must be up first:
//   make compose-up && make smoke
import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./e2e",
  timeout: 30_000,
  retries: 1,
  use: {
    // E2E_BASE_URL lets a dev server (pnpm dev) stand in for the compose
    // storefront while iterating on fixes.
    baseURL: process.env.E2E_BASE_URL ?? "http://localhost:3000",
    // Trace on first retry — enough to debug, cheap to run.
    trace: "retain-on-failure",
  },
  expect: {
    timeout: 10_000,
  },
});
