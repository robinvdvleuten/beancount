import { test, expect } from "@playwright/test";
import { accountRow, failBalances, gotoReport, mockBalances, pageErrors } from "./helpers";

test.describe("Income Statement", () => {
  test("renders page with header", async ({ page }) => {
    const errors = pageErrors(page);

    await gotoReport(page, "/income-statement");

    await expect(page.getByRole("heading", { name: "Income Statement" })).toBeVisible();
    await expect(page.getByRole("table", { name: "Income" })).toBeVisible();

    expect(errors).toEqual([]);
  });

  test("shows each section in a table of its own, with its accounts", async ({ page }) => {
    await gotoReport(page, "/income-statement");

    await expect(page.getByRole("table")).toHaveCount(2);
    await expect(accountRow(page, "Income", "Match401k")).toContainText("-27,500.00");
    await expect(accountRow(page, "Expenses", "Home")).toContainText("80,760.97");
    await expect(accountRow(page, "Expenses", "Rent")).toContainText("74,400.00");
  });

  test("indents each account under its parent", async ({ page }) => {
    await gotoReport(page, "/income-statement");

    // Expenses, Expenses:Home and Expenses:Home:Rent, each a step further in
    const indent = (account: string) =>
      accountRow(page, "Expenses", account).getByRole("cell").first();
    await expect(indent("Expenses")).toHaveCSS("padding-left", "12px");
    await expect(indent("Home")).toHaveCSS("padding-left", "32px");
    await expect(indent("Rent")).toHaveCSS("padding-left", "52px");
  });

  test("lists the amounts in other currencies beside the main one", async ({ page }) => {
    await gotoReport(page, "/income-statement");

    const expensesTable = page.getByRole("table", { name: "Expenses" });
    await expect(expensesTable.getByRole("columnheader")).toHaveText(["", "USD", "Other"]);

    const total = accountRow(page, "Expenses", "Expenses");
    await expect(total).toContainText("243,036.78");
    await expect(total).toContainText("55,000.00 IRAUSD");
    await expect(total).toContainText("184.00 VACHR");
  });

  test("displays high precision decimal strings without rounding", async ({ page }) => {
    await mockBalances(page, {
      roots: [
        {
          name: "Income",
          depth: 0,
          balance: { BTC: "0.123456789012345678" },
          children: [
            {
              name: "Income:Mining",
              account: "Income:Mining",
              depth: 1,
              balance: { BTC: "0.123456789012345678" },
            },
          ],
        },
      ],
      currencies: ["BTC"],
    });

    await page.goto("/income-statement");

    await expect(page.getByRole("columnheader", { name: "BTC", exact: true })).toBeVisible();
    await expect(accountRow(page, "Income", "Mining")).toContainText("0.123456789012345678");
  });

  test("shows loading state until the balances arrive", async ({ page }) => {
    let release = () => {};
    const held = new Promise<void>((resolve) => (release = resolve));
    await page.route("**/api/balances**", async (route) => {
      await held;
      await route.continue();
    });

    await page.goto("/income-statement");

    const loading = page.getByRole("status", { name: "Loading" });
    await expect(loading).toBeVisible();

    release();
    await expect(page.getByRole("table", { name: "Income" })).toBeVisible();
    await expect(loading).toHaveCount(0);
  });

  test("shows empty state when API returns no rows", async ({ page }) => {
    await mockBalances(page, { roots: [], currencies: [] });

    await page.goto("/income-statement");

    await expect(page.getByText("No income or expense transactions found.")).toBeVisible();
    await expect(page.getByRole("table")).toHaveCount(0);
  });

  test("shows the server's error when the API fails", async ({ page }) => {
    await failBalances(page, "the ledger failed to load");

    await page.goto("/income-statement");

    await expect(page.getByRole("alert")).toContainText("the ledger failed to load");
  });
});
