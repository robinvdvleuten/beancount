import { Navigate } from "@solidjs/router";
import BalanceSheet from "./routes/balance-sheet";
import Editor from "./routes/editor";
import Errors from "./routes/errors";
import IncomeStatement from "./routes/income-statement";
import Query from "./routes/query";
import TrialBalance from "./routes/trial-balance";

// The pages, in the sidebar's order. A report's link carries the chosen
// valuation; the errors' shows only while the ledger has some.
export const pages = [
  {
    path: "/income-statement",
    component: IncomeStatement,
    info: { title: "Income Statement", report: true },
  },
  {
    path: "/balance-sheet",
    component: BalanceSheet,
    info: { title: "Balance Sheet", report: true },
  },
  {
    path: "/trial-balance",
    component: TrialBalance,
    info: { title: "Trial Balance", report: true },
  },
  { path: "/query", component: Query, info: { title: "Query" } },
  { path: "/editor", component: Editor, info: { title: "Editor" } },
  { path: "/errors", component: Errors, info: { title: "Errors", errors: true } },
];

const routes = [{ path: "/", component: () => <Navigate href={pages[0]!.path} /> }, ...pages];

export default routes;
