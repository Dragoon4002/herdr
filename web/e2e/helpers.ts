import { expect, type Page } from "@playwright/test";

export const PASSPHRASE = "correct horse battery";

export async function openSignedIn(page: Page, path: string) {
  await page.goto(path);
  await page.getByLabel("Master passphrase").fill(PASSPHRASE);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(new RegExp(`${path === "/" ? "/$" : path}`));
  await expect(page.getByRole("banner").getByTestId("mode-badge")).toBeVisible();
}
