import { expect, test, type Page } from "@playwright/test";
import { openSignedIn } from "./helpers";

const PHONE = { width: 390, height: 844 };

async function shoot(page: Page, name: string) {
  await page.screenshot({ path: `e2e/screens/${name}.png`, fullPage: true });
  const desktop = page.viewportSize()!;
  await page.setViewportSize(PHONE);
  await page.waitForTimeout(400);
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(overflow, `${name} scrolls sideways on a phone`).toBeLessThanOrEqual(0);
  await page.screenshot({ path: `e2e/screens/${name}-mobile.png`, fullPage: true });
  await page.setViewportSize(desktop);
}

test("a manager creates a fund, sees the dashboard and settles", async ({ page }) => {
  await openSignedIn(page, "/fund");
  await expect(page.getByTestId("network-badge").first()).toContainText("Hedera testnet");
  await expect(page.getByRole("heading", { name: "Create your fund" })).toBeVisible();
  await expect(page.getByRole("button", { name: "hNVDA" })).toHaveAttribute("aria-pressed", "true");
  await shoot(page, "fund-create");

  await page.getByLabel("Fund name").fill("Herdr Alpha");
  await page.getByLabel("Share symbol").fill("HALPHA");
  await page.getByRole("button", { name: "hSOL" }).click();
  await page.getByRole("button", { name: "Deploy fund" }).click();
  await expect(page.getByText("Registering AI identity on Hedera (HCS-14)")).toBeVisible();
  await expect(page.locator("[aria-current=step]")).toContainText("Deploying vault", { timeout: 5_000 });
  await page.screenshot({ path: "e2e/screens/fund-deploying.png" });
  await page.getByRole("button", { name: "Open fund dashboard" }).click({ timeout: 10_000 });

  await expect(page.getByRole("heading", { name: "Herdr Alpha" })).toBeVisible();
  await expect(page.getByText("Net asset value")).toBeVisible();
  await expect(page.getByRole("link", { name: /Vault on HashScan/ })).toHaveAttribute("href", /^https:\/\/hashscan\.io\/testnet\/contract\/0x/);
  await expect(page.getByRole("link", { name: /Topic 0\.0\./ })).toHaveAttribute("href", /hashscan\.io\/testnet\/topic\//);
  await expect(page.getByText(/Fund swapped 1000 hUSDC for 5.41 hNVDA/)).toBeVisible();
  await page.waitForTimeout(800);
  await shoot(page, "fund-dashboard");

  await page.getByRole("button", { name: "Settle now" }).click();
  await expect(page.getByRole("link", { name: /View transaction/ })).toHaveAttribute("href", /hashscan\.io\/testnet\/transaction\/0x/, { timeout: 10_000 });
  await expect(page.getByRole("button", { name: "Settle now" })).toBeDisabled();
});

test("markets list h-tokens by kind with their price source", async ({ page }) => {
  await openSignedIn(page, "/markets");
  await expect(page.getByRole("link", { name: /hBTC/ })).toBeVisible();
  await page.getByRole("tab", { name: "Stocks" }).click();
  await expect(page.getByRole("cell", { name: "Hyperliquid xyz:NVDA" })).toBeVisible();
  await shoot(page, "markets-htokens");
  await page.getByRole("tab", { name: "Index" }).click();
  await expect(page.getByRole("link", { name: /hSP500/ })).toBeVisible();
});

test("the verdict card renders fully in the asset page's side column", async ({ page }) => {
  await openSignedIn(page, "/markets/NVDA");
  await page.getByRole("button", { name: "Run committee now" }).click();
  const card = page.getByRole("article", { name: /Committee verdict on NVDA/ });
  await expect(card).toBeVisible({ timeout: 10_000 });
  await expect(card.getByText("Bull case")).toBeVisible();
  await page.waitForTimeout(1_500);
  await card.screenshot({ path: "e2e/screens/asset-verdict-card.png" });
  await shoot(page, "asset-verdict");
});
