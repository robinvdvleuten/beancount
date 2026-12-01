import { type Component, For, Match, Show, Switch, createResource } from "solid-js";
import { useSearchParams } from "@solidjs/router";
import { latest } from "../lib/api";
import { fetchBalances } from "../lib/balances";
import { FinancialReport } from "../components/financial-report";
import { Page } from "../components/page";
import { FileChangeToast, Toasts } from "../components/toast";

const IncomeStatement: Component = () => {
  // The period lives in the URL (?from=&to=), so reloading or sharing keeps it
  const [searchParams, setSearchParams] = useSearchParams<{
    from: string;
    to: string;
    valuation: string;
  }>();
  const [data, { refetch }] = createResource(
    () => ({
      period: { startDate: searchParams.from, endDate: searchParams.to },
      valuation: searchParams.valuation,
    }),
    ({ period, valuation }) => fetchBalances(["Income", "Expenses"], period, valuation),
  );

  // The picker offers each operating currency once a report has listed them
  const operatingCurrencies = () => latest(data)?.operatingCurrencies;

  const incomeSections = () => FinancialReport.getSections(data()?.roots, ["Income"]);
  const expenseSections = () => FinancialReport.getSections(data()?.roots, ["Expenses"]);
  const hasRows = () => incomeSections().length > 0 || expenseSections().length > 0;

  return (
    <>
      <Page.Root>
        <FinancialReport.Toolbar>
          <FinancialReport.DateField
            label="From"
            value={searchParams.from}
            onChange={(from) => setSearchParams({ from })}
          />
          <FinancialReport.DateField
            label="To"
            value={searchParams.to}
            onChange={(to) => setSearchParams({ to })}
          />
          <Show when={searchParams.from || searchParams.to}>
            <button
              type="button"
              class="btn btn-ghost btn-sm"
              onClick={() => setSearchParams({ from: undefined, to: undefined })}
            >
              All time
            </button>
          </Show>
          <FinancialReport.ValuationField
            value={searchParams.valuation}
            operatingCurrencies={operatingCurrencies()}
            onChange={(valuation) => setSearchParams({ valuation })}
          />
        </FinancialReport.Toolbar>
        <Switch>
          <Match when={data.loading}>
            <Page.Loading />
          </Match>

          <Match when={data.error as Error | undefined}>
            {(error) => <Page.Error error={error()} />}
          </Match>

          <Match when={data()}>
            {(report) => (
              <Show
                when={hasRows()}
                fallback={<Page.Empty>No income or expense transactions found.</Page.Empty>}
              >
                <FinancialReport.Grid>
                  <FinancialReport.Column>
                    <For each={incomeSections()}>
                      {(section) => (
                        <FinancialReport.Table
                          section={section}
                          currencies={report().currencies}
                          operatingCurrencies={report().operatingCurrencies}
                        />
                      )}
                    </For>
                  </FinancialReport.Column>
                  <FinancialReport.Column>
                    <For each={expenseSections()}>
                      {(section) => (
                        <FinancialReport.Table
                          section={section}
                          currencies={report().currencies}
                          operatingCurrencies={report().operatingCurrencies}
                        />
                      )}
                    </For>
                  </FinancialReport.Column>
                </FinancialReport.Grid>
              </Show>
            )}
          </Match>
        </Switch>
      </Page.Root>

      <Toasts>
        <FileChangeToast onReload={() => void refetch()} />
      </Toasts>
    </>
  );
};

export default IncomeStatement;
