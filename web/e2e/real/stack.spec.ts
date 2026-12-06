import { expect, test, type Cookie, type Page } from "@playwright/test";

test.skip(process.env.E2E_REAL !== "1" || !process.env.E2E_PASSPHRASE, "needs E2E_REAL=1 and E2E_PASSPHRASE against a running stack");

let session: Cookie[] = [];

// Login is rate limited (5/min), so the worker signs in once through the form and reuses the cookie.
test.beforeAll(async ({ browser }) => {
  const page = await browser.newPage();
  await page.goto("/");
  await page.getByLabel("Master passphrase").fill(process.env.E2E_PASSPHRASE ?? "");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("banner").getByTestId("mode-badge")).toHaveText(/paper/i);
  // An executor restart relocks the wallet; unlocking through the API avoids racing the wallet gate's first render.
  await page.request.post("/api/executor/wallet/unlock", { data: { passphrase: process.env.E2E_PASSPHRASE } });
  session = await page.context().cookies();
  await page.close();
});

async function signIn(page: Page, path: string) {
  await page.context().addCookies(session);
  await page.goto(path);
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

test("the cooldown is editable: tightening applies, loosening waits for confirm", async ({ page }) => {
  await signIn(page, "/limits");
  const cooldown = () => page.getByRole("textbox", { name: "Cooldown after a denial" });
  const original = await cooldown().inputValue();
  const tighter = String(Number(original) + 60);
  await cooldown().fill(tighter);
  await page.getByRole("button", { name: "Tighten" }).click();
  await expect(page.getByText(/Cooldown after a denial tightened/)).toBeVisible();
  await expect(cooldown()).toHaveValue(tighter);
  await cooldown().fill(original);
  await page.getByRole("button", { name: "Request" }).click();
  await page.getByRole("button", { name: /^Confirm Cooldown after a denial/ }).click();
  await expect(cooldown()).toHaveValue(original);
});

test("NVDA shows the SODAX market hours the gate uses", async ({ page }) => {
  await signIn(page, "/markets/NVDA");
  const stocks = await (await page.request.get("/api/marketdata/stocks")).json();
  const text = stocks.market_open ? "US stock market open: tokenized stocks are trading" : "US stock market closed — tokenized stocks trade Mon 02:00 – Sat 02:00 Berlin";
  await expect(page.getByText(text)).toBeVisible();
});

// Spends one real committee run (~60k Groq tokens): opt in with E2E_COMMITTEE=1.
test("run committee now streams live steps and ends in a verdict card", async ({ page }) => {
  test.skip(process.env.E2E_COMMITTEE !== "1", "needs E2E_COMMITTEE=1");
  test.setTimeout(240_000);
  await signIn(page, "/markets/HBAR");
  await page.getByRole("button", { name: "Run committee now" }).click();
  await expect(page.getByRole("button", { name: /Committee running/ })).toBeDisabled();
  await expect(page.getByText("Technical analyst")).toBeVisible({ timeout: 60_000 });
  await page.screenshot({ path: "test-results/committee-analysts.png" });
  await expect(page.getByText(/Bull, round 1/)).toBeVisible({ timeout: 120_000 });
  await page.screenshot({ path: "test-results/committee-debate.png" });
  await expect(page.getByText(/^Verdict: /)).toBeVisible({ timeout: 180_000 });
  await expect(page.getByRole("button", { name: "Run committee now" })).toBeEnabled();
  await page.screenshot({ path: "test-results/committee-verdict.png", fullPage: true });
  await page.getByRole("link", { name: /Open decision #/ }).click();
  await expect(page.getByText("How the committee got there")).toBeVisible();
});

test("a stored committee run renders", async ({ page }) => {
  await signIn(page, "/decisions");
  await page.getByRole("link", { name: /HBAR/ }).first().click();
  await expect(page).toHaveURL(/\/decisions\/\d+/);
  await expect(page.getByText(/Bull|Forecast filter/).first()).toBeVisible();
});
