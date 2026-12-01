import { expect, type Page } from "@playwright/test";
import type { SourceResponse } from "../src/types";

/** The page's uncaught errors so far, to assert there were none. */
export function pageErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  return errors;
}

/** Opens a report and waits for its balances. */
export async function gotoReport(page: Page, path: string) {
  const balancesLoaded = page.waitForResponse(
    (response) => response.url().includes("/api/balances") && response.ok(),
  );
  await page.goto(path);
  await balancesLoaded;
}

/** The row of an account, named by its last component, in a section's table. */
export function accountRow(page: Page, tableName: string, accountName: string) {
  return page
    .getByRole("table", { name: tableName })
    .locator("tbody tr")
    .filter({ has: page.getByRole("cell", { name: accountName, exact: true }) })
    .first();
}

/** Answers every balances request with body instead of the server's. */
export async function mockBalances(page: Page, body: object) {
  await page.route("**/api/balances**", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) }),
  );
}

/** Fails every balances request with message, as the server words its errors. */
export async function failBalances(page: Page, message: string) {
  await page.route("**/api/balances**", (route) =>
    route.fulfill({ status: 500, contentType: "text/plain", body: message }),
  );
}

/** A parameter of the page's address, however the address spells it. */
export const searchParam = (page: Page, name: string) => new URL(page.url()).searchParams.get(name);

/** Opens the editor and waits for the root file to show. */
export async function gotoEditor(page: Page) {
  await page.goto("/editor", { waitUntil: "networkidle" });
  await expect(page.locator(".cm-content")).toContainText("commodity USD");
}

/** The root file as the server has it, to restore after a test changes it. */
export async function getSource(page: Page) {
  const response = await page.request.get("/api/source");
  expect(response.ok()).toBeTruthy();
  return (await response.json()) as SourceResponse;
}

export async function putSource(page: Page, source: string) {
  const response = await page.request.put("/api/source", { data: { source } });
  expect(response.ok()).toBeTruthy();
  return (await response.json()) as SourceResponse;
}
