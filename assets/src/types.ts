export interface AccountInfo {
  name: string;
  type: string;
}

export interface EditorError {
  type: string;
  /** The message alone; where it is, is in position */
  message: string;
  position?: {
    filename: string;
    line: number;
    column: number;
  };
}

export interface Files {
  root: string;
  includes: string[];
}

/** What GET and PUT /api/source answer with. */
export interface SourceResponse {
  source: string;
  fingerprint: string;
  errors: EditorError[];
  files: Files;
}

export interface BalanceNode {
  name: string;
  account?: string;
  /** How deep the node is nested in its section, whose root is at 0 */
  depth: number;
  balance: Record<string, string>;
  children?: BalanceNode[];
}

export interface BalancesResponse {
  roots: BalanceNode[];
  currencies: string[];
  operatingCurrencies?: string[];
}

/** What the server writes into index.html for the page to read (lib/meta.ts). */
export interface Metadata {
  version: string;
  commitSHA: string;
  readOnly: boolean;
  watching: boolean;
  title: string;
}
