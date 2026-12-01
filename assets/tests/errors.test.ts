import { test, expect } from "@playwright/test";
import type { SourceResponse } from "../src/types";
import { getSource, putSource, searchParam } from "./helpers";

test.describe("Ledger errors", () => {
  test("shows no count for a ledger without errors", async ({ page }) => {
    // Without the answer, no count would show whatever the ledger holds
    const source = page.waitForResponse(
      (response) => new URL(response.url()).pathname === "/api/source",
    );
    await page.goto("/income-statement", { waitUntil: "networkidle" });
    expect(((await (await source).json()) as SourceResponse).errors).toEqual([]);
    await expect(page.getByRole("link", { name: /^Errors/ })).toHaveCount(0);
  });

  test("lists each error and opens the editor at its line", async ({ page }) => {
    const { source: originalSource, files } = await getSource(page);
    // A failing balance assertion, the last line of the ledger
    const failing = "2099-01-01 balance Assets:US:BofA:Checking 1.00 USD";
    const failingLine = originalSource.trimEnd().split("\n").length + 1;

    try {
      await putSource(page, `${originalSource.trimEnd()}\n${failing}\n`);

      // Every page shows the count
      await page.goto("/balance-sheet", { waitUntil: "networkidle" });
      const count = page.getByRole("link", { name: "Errors (1)" });
      await expect(count).toBeVisible();

      // The errors page lists the error with its file and line, which its
      // message leaves out
      await count.click();
      await page.waitForURL("/errors");
      const errors = page.getByRole("list", { name: "Ledger errors" }).getByRole("listitem");
      await expect(errors).toHaveCount(1);
      const location = errors.getByRole("link", { name: `example.beancount:${failingLine}` });
      await expect(location).toBeVisible();
      await expect(errors.getByRole("paragraph")).toContainText("Assets:US:BofA:Checking");
      await expect(errors.getByRole("paragraph")).not.toContainText("example.beancount");

      // Following it opens the editor with that line in view and selected
      await location.click();
      await page.waitForURL(/\/editor\?/);
      expect(searchParam(page, "file")).toBe(files.root);
      expect(searchParam(page, "line")).toBe(String(failingLine));

      const line = page.locator(".cm-line", { hasText: failing });
      await expect(line).toBeInViewport();
      await expect.poll(() => page.evaluate("String(getSelection())")).toBe(failing);
    } finally {
      await putSource(page, originalSource);
    }
  });
});
