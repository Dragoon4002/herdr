import { expect, test } from "@playwright/test";
import { openSignedIn } from "./helpers";

test("asking the advisor streams a committee verdict", async ({ page }) => {
  await openSignedIn(page, "/");
  await page.getByRole("button", { name: "How does NVDA look?" }).click();
  await expect(page.getByText("Committee verdict on NVDA")).toBeVisible({ timeout: 20_000 });
  await expect(page.getByRole("link", { name: /Read the full debate/ })).toBeVisible();
});

test("a fired monitor ends in a decision linked from the event feed", async ({ page }) => {
  await openSignedIn(page, "/portfolio");
  await expect(page.getByText(/Monitor fired on HBAR/).first()).toBeVisible({ timeout: 15_000 });
  await expect(page.getByText(/Filled HBAR at/).first()).toBeVisible({ timeout: 15_000 });
  await page.getByRole("button", { name: /Event feed/ }).click();
  await page.getByRole("dialog").getByRole("link", { name: /Filled HBAR at/ }).first().click();
  await expect(page).toHaveURL(/\/decisions\/43$/);
});

test("a held trade is approved and becomes an order", async ({ page }) => {
  await openSignedIn(page, "/approvals");
  await expect(page.getByRole("article", { name: "Buy NVDA with $250" })).toBeVisible();
  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page.getByText("Nothing waiting for you")).toBeVisible();
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("menuitem", { name: "Orders" }).click();
  await page.getByRole("tab", { name: /History/ }).click();
  await expect(page.getByText(/NVDA/).first()).toBeVisible();
});

test("the risk gate denial and its reason are shown", async ({ page }) => {
  await openSignedIn(page, "/");
  await page.getByRole("button", { name: "Buy $500 TSLA" }).click();
  await page.getByRole("button", { name: "Execute trade" }).click({ timeout: 20_000 });
  await expect(page.getByRole("alert").filter({ hasText: /Risk gate denied: max position/ })).toBeVisible();
});

test("a plain-English strategy gets rules and a backtest", async ({ page }) => {
  await openSignedIn(page, "/strategies/new");
  await page.getByRole("button", { name: "Use an example" }).click();
  await page.getByRole("button", { name: "Turn into rules" }).click();
  await expect(page.getByText("What Herdr understood")).toBeVisible();
  await page.getByRole("button", { name: "Run backtest" }).click();
  await expect(page.getByText("Sharpe")).toBeVisible({ timeout: 15_000 });
  await expect(page.getByRole("img", { name: /Equity curve/ })).toBeVisible();
});

test("the kill switch pauses everything after confirmation", async ({ page }) => {
  await openSignedIn(page, "/portfolio");
  await page.getByRole("button", { name: "Pause all" }).click();
  await page.getByRole("button", { name: "Pause and cancel orders" }).click();
  await expect(page.getByRole("button", { name: "Resume trading" })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: /paused/i })).toBeVisible();
});
