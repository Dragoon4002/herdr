import { expect, test, type Page } from "@playwright/test";

test.skip(process.env.E2E_REAL !== "1" || !process.env.E2E_PASSPHRASE, "needs E2E_REAL=1 and E2E_PASSPHRASE against a running stack");

async function signIn(page: Page, path: string) {
  await page.goto(path);
  await page.getByLabel("Master passphrase").fill(process.env.E2E_PASSPHRASE ?? "");
  await page.getByRole("button", { name: "Sign in" }).click();
  // An executor restart relocks the wallet until the passphrase is entered again.
  const unlock = page.getByRole("button", { name: "Unlock" });
  await page.getByRole("heading").first().waitFor();
  if (await unlock.isVisible()) {
    await page.getByLabel("Master passphrase").fill(process.env.E2E_PASSPHRASE ?? "");
    await unlock.click();
  }
  await expect(page.getByRole("banner").getByTestId("mode-badge")).toHaveText(/paper/i);
}

test("models settings list the bound connection", async ({ page }) => {
  await signIn(page, "/settings");
  await expect(page.getByRole("button", { name: /^Test / }).first()).toBeVisible();
});

test("limits show executor keys", async ({ page }) => {
  await signIn(page, "/limits");
  await expect(page.getByText("Risk per trade")).toBeVisible();
  await expect(page.getByText("Daily spend cap")).toBeVisible();
});

test("orders render the executor ledger", async ({ page }) => {
  await signIn(page, "/orders");
  await page.getByRole("tab", { name: /History/ }).click();
  await expect(page.getByRole("tabpanel").getByRole("listitem").first()).toBeVisible();
});

test("a stored committee run renders", async ({ page }) => {
  await signIn(page, "/decisions");
  await page.getByRole("link", { name: /HBAR/ }).first().click();
  await expect(page).toHaveURL(/\/decisions\/\d+/);
  await expect(page.getByText(/Bull|Forecast filter/).first()).toBeVisible();
});
