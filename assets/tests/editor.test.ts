import { test, expect } from "@playwright/test";
import { getSource, gotoEditor, pageErrors, putSource } from "./helpers";

test.describe("Editor", () => {
  test("renders page with file content", async ({ page }) => {
    const errors = pageErrors(page);

    await gotoEditor(page);

    expect(errors).toEqual([]);
  });

  test("saves the file", async ({ page }) => {
    const consoleErrors: string[] = [];
    page.on("console", (message) => {
      if (message.type() === "error") {
        consoleErrors.push(message.text());
      }
    });

    await gotoEditor(page);
    // From the API, as CodeMirror renders only the lines in view
    const { source: originalSource } = await getSource(page);

    try {
      const testComment = "; Test comment added by Playwright";
      await page.locator(".cm-content").click();
      await page.keyboard.press("ControlOrMeta+End");
      await page.keyboard.type(`\n${testComment}`);
      await page.getByRole("button", { name: "Save" }).click();

      await expect(page.getByText("File saved")).toBeVisible();
      expect((await getSource(page)).source).toContain(testComment);
      expect(consoleErrors).toEqual([]);
    } finally {
      await putSource(page, originalSource);
    }
  });

  test("shows a save's errors in the editor and the sidebar", async ({ page }) => {
    await gotoEditor(page);
    const { source: originalSource } = await getSource(page);

    try {
      await page.locator(".cm-content").click();
      await page.keyboard.press("ControlOrMeta+a");
      await page.keyboard.type("12345");
      await page.getByRole("button", { name: "Save" }).click();

      await expect(page.locator(".cm-lintRange-error")).toHaveCount(1);
      await expect(page.getByRole("link", { name: "Errors (1)" })).toBeVisible();
    } finally {
      await putSource(page, originalSource);
    }
  });

  test("shows the server's error when a save fails", async ({ page }) => {
    await gotoEditor(page);
    await page.route("**/api/source", (route) =>
      route.request().method() === "PUT"
        ? route.fulfill({ status: 500, contentType: "text/plain", body: "Failed to write file" })
        : route.continue(),
    );

    await page.locator(".cm-content").click();
    await page.keyboard.type("; unsaved");
    await page.getByRole("button", { name: "Save" }).click();

    await expect(page.getByRole("alert")).toContainText("Failed to write file");
    // The edit is still there to save again
    await expect(page.locator(".cm-content")).toContainText("; unsaved");
  });

  test("shows context-aware autocomplete", async ({ page }) => {
    await gotoEditor(page);

    await page.locator(".cm-content").click();
    await page.keyboard.press("ControlOrMeta+End");
    await page.keyboard.type('\n\n2024-01-01 * "Test transaction"\n  Assets:U');
    await page.keyboard.press("ControlOrMeta+Space");

    await expect(page.locator(".cm-tooltip-autocomplete")).toContainText("Assets:US:BofA");
  });

  test("autocompletes non-leading account segments", async ({ page }) => {
    await gotoEditor(page);

    await page.locator(".cm-content").click();
    await page.keyboard.press("ControlOrMeta+End");
    await page.keyboard.type('\n\n2024-01-01 * "Test transaction"\n  Rent');
    await page.keyboard.press("ControlOrMeta+Space");

    const autocompleteTooltip = page.locator(".cm-tooltip-autocomplete");
    await expect(autocompleteTooltip).toContainText("Expenses:Home:Rent");

    await page.keyboard.press("Escape");
    await page.keyboard.type("\n\n2024-01-01 close BofA");
    await page.keyboard.press("ControlOrMeta+Space");

    await expect(autocompleteTooltip).toContainText("Assets:US:BofA");
  });

  test("renders syntax highlighting", async ({ page }) => {
    await gotoEditor(page);

    // CodeMirror wraps each highlighted token in a span with the style's class
    await expect(page.locator(".cm-content span[class]").first()).toBeVisible();
  });

  test("names the file, without a selector, when the ledger has no includes", async ({ page }) => {
    await gotoEditor(page);

    await expect(page.getByLabel("Current file")).toHaveText("example.beancount");
    await expect(page.getByLabel("Select file")).toHaveCount(0);
  });

  test("selects an included file, and closes the selector on a click outside", async ({ page }) => {
    const { source: originalSource } = await getSource(page);

    try {
      await putSource(page, `${originalSource.trimEnd()}\ninclude "kitchensink.beancount"\n`);
      await gotoEditor(page);

      const fileSelector = page.getByLabel("Select file");
      const included = page.getByRole("listitem").filter({ hasText: "kitchensink.beancount" });
      await expect(fileSelector).toHaveText("example.beancount");

      await fileSelector.click();
      await expect(included).toBeVisible();
      await page.locator(".cm-editor").click();
      await expect(included).toBeHidden();

      await fileSelector.click();
      await included.click();
      await expect(fileSelector).toHaveText("kitchensink.beancount");
      await expect(page.locator(".cm-content")).toContainText("Kitchen Sink Example");
      await expect(included).toBeHidden();
    } finally {
      await putSource(page, originalSource);
    }
  });

  test("keeps the file selector when the requested file cannot be shown", async ({ page }) => {
    const { source: originalSource } = await getSource(page);

    try {
      await putSource(page, `${originalSource.trimEnd()}\ninclude "kitchensink.beancount"\n`);
      await page.goto("/editor?file=/nope");
      await expect(page.getByRole("alert")).toBeVisible();

      await page.getByLabel("Select file").click();
      await page.getByRole("listitem").filter({ hasText: "example.beancount" }).click();
      await expect(page.locator(".cm-content")).toContainText("commodity USD");
    } finally {
      await putSource(page, originalSource);
    }
  });
});
