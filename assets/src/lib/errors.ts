import { createResource, createRoot } from "solid-js";
import type { SourceResponse } from "../types";
import { getJSON, latest } from "./api";

// One store of the ledger's errors for every page, so the sidebar's count,
// the errors page and the editor's diagnostics agree.
const [ledgerErrors, { mutate, refetch }] = createRoot(() =>
  createResource(() => getJSON<Pick<SourceResponse, "errors" | "files">>("/api/source")),
);

/** The ledger's load and validation errors, and the files they are in. */
export { ledgerErrors };

/** Replaces the ledger's errors with those a save answered with. */
export const setLedgerErrors = (response: SourceResponse) => void mutate(response);

/** Fetches the ledger's errors again, after a reload. */
export const refetchLedgerErrors = () => void refetch();

/** How many errors the ledger has, none while they cannot be fetched. */
export const ledgerErrorCount = (): number => latest(ledgerErrors)?.errors.length ?? 0;

/** A file's path relative to the root file's directory, as the editor shows it. */
export const relativePath = (filepath: string, root: string): string => {
  const directory = root.slice(0, root.lastIndexOf("/") + 1);
  return filepath.startsWith(directory) ? filepath.slice(directory.length) : filepath;
};

/** The editor's address opened at an error's file and line. */
export const editorHref = (position: { filename: string; line: number }): string =>
  `/editor?${new URLSearchParams({ file: position.filename, line: String(position.line) })}`;
