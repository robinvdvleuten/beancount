import { test, expect } from "@playwright/test";
import { accountRow, failBalances, gotoReport, mockBalances, pageErrors } from "./helpers";

test.describe("Balance Sheet", () => {
  test("renders page with header and navigation item", async ({ page }) => {
    const errors = pageErrors(page);

    await gotoReport(page, "/balance-sheet");

    await expect(page.getByRole("heading", { name: "Balance Sheet" })).toBeVisible();
    await expect(page.getByRole("heading")).toContainText("Example Beancount file");
    await expect(page).toHaveTitle("Balance Sheet - Example Beancount file");
    await expect(page.getByRole("link", { name: "Balance Sheet" })).toBeVisible();
    await expect(page.getByRole("table", { name: "Assets" })).toBeVisible();

    expect(errors).toEqual([]);
  });

  test("shows each section in a table of its own, with its accounts", async ({ page }) => {
    await gotoReport(page, "/balance-sheet");

    await expect(page.getByRole("table")).toHaveCount(3);
    await expect(accountRow(page, "Assets", "Assets")).toBeVisible();
    await expect(accountRow(page, "Assets", "BofA")).toBeVisible();
    await expect(accountRow(page, "Liabilities", "Liabilities")).toBeVisible();
    await expect(accountRow(page, "Liabilities", "AccountsPayable")).toBeVisible();
    await expect(accountRow(page, "Equity", "Equity")).toBeVisible();
    await expect(accountRow(page, "Equity", "Opening-Balances")).toBeVisible();
  });

  test("closes Income and Expenses into Equity", async ({ page }) => {
    await gotoReport(page, "/balance-sheet");

    // select account, sum(position) from close clear
    //   where account ~ '^Equity' group by account
    await expect(accountRow(page, "Equity", "Earnings")).toContainText("-96,099.32");
    const currentEarnings = page
      .getByRole("table", { name: "Equity" })
      .locator("tbody tr")
      .filter({
        has: page.getByRole("cell", { name: "Current", exact: true }),
        hasText: "-96,099.32",
      });
    await expect(currentEarnings).toHaveCount(1);
    await expect(accountRow(page, "Equity", "Conversions")).toContainText("0.02");
  });

  test("gives each operating currency a column", async ({ page }) => {
    await mockBalances(page, {
      roots: [{ name: "Assets", depth: 0, balance: { EUR: "10", USD: "20", GBP: "30" } }],
      currencies: ["EUR", "GBP", "USD"],
      operatingCurrencies: ["EUR", "USD"],
    });

    await page.goto("/balance-sheet");

    const headers = page.getByRole("table", { name: "Assets" }).getByRole("columnheader");
    await expect(headers).toHaveText(["", "EUR", "USD", "Other"]);
    const row = accountRow(page, "Assets", "Assets");
    await expect(row).toContainText("10.00");
    await expect(row).toContainText("20.00");
    await expect(row).toContainText("30.00 GBP");
  });

  test("shows empty state when API returns no rows", async ({ page }) => {
    await mockBalances(page, { roots: [], currencies: [] });

    await page.goto("/balance-sheet");

    await expect(page.getByText("No assets, liabilities, or equity accounts found.")).toBeVisible();
    await expect(page.getByRole("table")).toHaveCount(0);
  });

  test("shows the server's error when the API fails", async ({ page }) => {
    await failBalances(page, "the ledger failed to load");

    await page.goto("/balance-sheet");

    await expect(page.getByRole("alert")).toContainText("the ledger failed to load");
  });
});
