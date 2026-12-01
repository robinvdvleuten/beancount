import { test, expect } from "@playwright/test";
import { accountRow, gotoReport } from "./helpers";

// Expected amounts come from bean-query on testdata/example.beancount:
//   select cost(sum(position)), value(sum(position)) where account ~ '^Assets'

test.describe("Valuation", () => {
  test("reports value at cost by default", async ({ page }) => {
    await gotoReport(page, "/balance-sheet");

    await expect(page.getByLabel("Valuation")).toHaveValue("");
    await expect(page.getByLabel("Valuation").locator("option:checked")).toHaveText("At cost");
    await expect(accountRow(page, "Assets", "Assets")).toContainText("101,981.88");
    await expect(page).toHaveURL(/\/balance-sheet$/);
  });

  test("offers units, cost, market value and each operating currency", async ({ page }) => {
    await gotoReport(page, "/balance-sheet");

    await expect(page.getByLabel("Valuation").locator("option")).toHaveText([
      "Units",
      "At cost",
      "At market value",
      "Converted to USD",
    ]);
  });

  test("switching records the choice in the URL", async ({ page }) => {
    await gotoReport(page, "/balance-sheet");

    await page.getByLabel("Valuation").selectOption({ label: "At market value" });
    await expect(page).toHaveURL(/valuation=market/);
    await expect(accountRow(page, "Assets", "Assets")).toContainText("113,806.49");

    await page.getByLabel("Valuation").selectOption({ label: "Units" });
    await expect(page).toHaveURL(/valuation=units/);
    await expect(accountRow(page, "Assets", "Assets")).toContainText("RGAGX");

    await page.getByLabel("Valuation").selectOption({ label: "At cost" });
    await expect(page).toHaveURL(/\/balance-sheet$/);
    await expect(accountRow(page, "Assets", "Assets")).toContainText("101,981.88");
  });

  test("the sidebar links carry the choice to the other reports", async ({ page }) => {
    await gotoReport(page, "/balance-sheet?valuation=USD");
    await expect(page.getByLabel("Valuation").locator("option:checked")).toHaveText(
      "Converted to USD",
    );

    await page.getByRole("link", { name: "Trial Balance" }).click();
    await expect(page).toHaveURL(/\/trial-balance\?valuation=USD$/);
    await expect(page.getByLabel("Valuation").locator("option:checked")).toHaveText(
      "Converted to USD",
    );

    await page.getByRole("link", { name: "Income Statement" }).click();
    await expect(page).toHaveURL(/\/income-statement\?valuation=USD$/);
    await expect(page.getByLabel("Valuation").locator("option:checked")).toHaveText(
      "Converted to USD",
    );
  });
});
