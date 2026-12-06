import { expect, test } from "@playwright/test";
import { openSignedIn } from "./helpers";

const SCREENS = ["/", "/fund", "/portfolio", "/markets", "/markets/NVDA", "/decisions", "/decisions/42", "/approvals", "/orders", "/strategies", "/strategies/new", "/limits", "/settings"];
const SETTLE_MS = 1_500;

for (const path of SCREENS) {
  test(`screenshot ${path}`, async ({ page }) => {
    await openSignedIn(page, path);
    await page.waitForTimeout(SETTLE_MS);
    const name = path === "/" ? "advisor" : path.slice(1).replaceAll("/", "-");
    await page.screenshot({ path: `e2e/screens/${name}.png`, fullPage: true });
    await page.setViewportSize({ width: 390, height: 844 });
    await page.waitForTimeout(SETTLE_MS / 3);
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(overflow, `${path} scrolls sideways on a phone`).toBeLessThanOrEqual(0);
    await page.screenshot({ path: `e2e/screens/${name}-mobile.png` });
  });
}

test("screenshot setup and login", async ({ page }) => {
  await page.goto("/setup");
  await expect(page.getByRole("heading", { name: "Secure this instance" })).toBeVisible();
  await page.screenshot({ path: "e2e/screens/setup.png" });
  await page.goto("/login");
  await page.screenshot({ path: "e2e/screens/login.png" });
});
