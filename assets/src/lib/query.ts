import { getJSON, jsonBody } from "./api";

export type QueryFormat = "text" | "csv";

// runQuery runs one BQL statement on the server and returns what
// `beancount query` prints for it, including the error it prints on stderr
// for a statement that does not parse or compile.
export const runQuery = async (query: string, format: QueryFormat): Promise<string> =>
  (await getJSON<{ output: string }>("/api/query", jsonBody("POST", { query, format }))).output;
