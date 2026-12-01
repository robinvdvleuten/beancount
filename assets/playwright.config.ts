import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import { defineConfig, devices } from "@playwright/test";

// A port of the tests' own, and never a server that already runs there: the
// tests save through the editor, and would overwrite the ledger of a
// developer's `beancount web` on its default 8080.
const origin = "http://localhost:8089";

// For the same reason the server runs on a copy of the ledger, in a
// directory of this run's own, so testdata stays as it was. Each worker
// loads this file too, and finds the directory the runner made, whose
// ledgers it leaves as the tests have them.
const ledgerDir = (process.env.BEANCOUNT_E2E_LEDGERS ??= fs.mkdtempSync(
  path.join(os.tmpdir(), "beancount-e2e-"),
));
for (const ledger of ["example.beancount", "kitchensink.beancount"]) {
  fs.cpSync(path.join(import.meta.dirname, "../testdata", ledger), path.join(ledgerDir, ledger), {
    force: false,
  });
}

export default defineConfig({
  testDir: "./tests",
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  // The tests share one ledger, which some of them change
  workers: 1,
  reporter: "list",
  webServer: {
    command: `../beancount web "${path.join(ledgerDir, "example.beancount")}" --port ${new URL(origin).port}`,
    url: origin,
    reuseExistingServer: false,
    timeout: 30000,
    stdout: "pipe",
    stderr: "pipe",
  },
  use: {
    baseURL: origin,
    trace: "on-first-retry",
  },
  projects: [
    {
      name: "chromium",
      use: { ...devices["Desktop Chrome"] },
    },
  ],
  timeout: 30000,
});
