import { defineConfig, devices } from "@playwright/test";

// Live compose stack: E2E_REAL=1 E2E_PASSPHRASE=... pnpm exec playwright test -c playwright.real.config.ts
export default defineConfig({
  testDir: "e2e/real",
  timeout: 60_000,
  expect: { timeout: 15_000 },
  workers: 1,
  reporter: [["list"]],
  use: { baseURL: process.env.E2E_BASE_URL ?? "http://localhost:3000", trace: "retain-on-failure", ...devices["Desktop Chrome"], viewport: { width: 1440, height: 960 } },
});
