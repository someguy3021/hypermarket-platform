import { defineConfig } from "vitest/config";
import path from "node:path";

export default defineConfig({
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.ts", "src/**/*.test.tsx"],
    // The FSD alias used across the codebase.
    alias: {
      "@": path.resolve(__dirname, "src"),
    },
    coverage: {
      reporter: ["json-summary"],
      include: ["src/**"],
    },
  },
});
