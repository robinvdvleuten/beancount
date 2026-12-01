import { test, expect } from "@playwright/test";
import { accountRow, failBalances, gotoReport, mockBalances, pageErrors } from "./helpers";

test.describe("Trial Balance", () => {
  test("renders every account type in the ledger's order", async ({ page }) => {
    const errors = pageErrors(page);

    await gotoReport(page, "/trial-balance");

    await expect(page.getByRole("heading", { name: "Trial Balance" })).toBeVisible();
    await expect(page).toHaveTitle("Trial Balance - Example Beancount file");
    await expect
      .poll(() =>
        page
          .getByRole("table")
          .evaluateAll((tables) => tables.map((table) => table.getAttribute("aria-label"))),
      )
      .toEqual(["Assets", "Liabilities", "Equity", "Income", "Expenses"]);

    expect(errors).toEqual([]);
  });

  test("marks its sidebar link as the current page", async ({ page }) => {
    await gotoReport(page, "/trial-balance");

    await expect(page.getByRole("link", { name: "Trial Balance" })).toHaveAttribute(
      "aria-current",
      "page",
    );

    // The current page's link keeps the text color of the others. The tests
    // compile without the DOM lib, so the page evaluates these as strings.
    const linkColor = (current: boolean) =>
      page.evaluate(
        `getComputedStyle(document.querySelector('aside a${current ? "[aria-current=page]" : ":not([aria-current])"}')).color`,
      );
    expect(await linkColor(true)).toEqual(await linkColor(false));
  });

  test("lines up the currency columns of every table", async ({ page }) => {
    await gotoReport(page, "/trial-balance");
    await expect(page.getByRole("table")).toHaveCount(5);

    // The tests compile without the DOM lib, so the page evaluates this as a string
    const edges: number[][] = await page.evaluate(
      `Array.from(document.querySelectorAll("table"), (table) =>
        Array.from(table.querySelectorAll("thead th"), (th) => th.getBoundingClientRect().left))`,
    );

    for (const columns of edges) {
      expect(columns).toEqual(edges[0]);
    }
  });

  test("totals match the balance sheet and income statement", async ({ page }) => {
    await gotoReport(page, "/trial-balance");
    const assets = await accountRow(page, "Assets", "Assets").textContent();
    const expenses = await accountRow(page, "Expenses", "Expenses").textContent();

    await gotoReport(page, "/balance-sheet");
    await expect(accountRow(page, "Assets", "Assets")).toHaveText(assets ?? "");

    await gotoReport(page, "/income-statement");
    await expect(accountRow(page, "Expenses", "Expenses")).toHaveText(expenses ?? "");
  });

  test("names each table after the ledger's account roots", async ({ page }) => {
    await mockBalances(page, {
      roots: [
        {
          name: "Activa",
          depth: 0,
          balance: { EUR: "10" },
          children: [
            { name: "Activa:Bank", account: "Activa:Bank", depth: 1, balance: { EUR: "10" } },
          ],
        },
      ],
      currencies: ["EUR"],
      operatingCurrencies: ["EUR"],
    });

    await page.goto("/trial-balance");

    await expect(accountRow(page, "Activa", "Activa")).toContainText("10.00");
    await expect(page.getByRole("cell", { name: "Bank", exact: true })).toBeVisible();
  });

  test("shows empty state when API returns no rows", async ({ page }) => {
    await mockBalances(page, { roots: [], currencies: [], operatingCurrencies: [] });

    await page.goto("/trial-balance");

    await expect(page.getByText("No accounts found.")).toBeVisible();
  });

  test("shows the server's error when the API fails", async ({ page }) => {
    await failBalances(page, "the ledger failed to load");

    await page.goto("/trial-balance");

    await expect(page.getByRole("alert")).toContainText("the ledger failed to load");
  });
});
