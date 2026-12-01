import { type Component, For, Match, Show, Switch, createResource } from "solid-js";
import { useSearchParams } from "@solidjs/router";
import { latest } from "../lib/api";
import { fetchBalances } from "../lib/balances";
import { FinancialReport } from "../components/financial-report";
import { Page } from "../components/page";
import { FileChangeToast, Toasts } from "../components/toast";

const TrialBalance: Component = () => {
  // The valuation lives in the URL (?valuation=), like the other reports'
  const [searchParams, setSearchParams] = useSearchParams<{ valuation: string }>();
  // No types: every account type, rooted under the ledger's own names
  const [data, { refetch }] = createResource(
    () => ({ valuation: searchParams.valuation }),
    ({ valuation }) => fetchBalances([], {}, valuation),
  );

  // The picker offers each operating currency once a report has listed them
  const operatingCurrencies = () => latest(data)?.operatingCurrencies;

  return (
    <>
      <Page.Root>
        <FinancialReport.Toolbar>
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
                when={report().roots.length > 0}
                fallback={<Page.Empty>No accounts found.</Page.Empty>}
              >
                <FinancialReport.Column>
                  <For each={report().roots}>
                    {(section) => (
                      <FinancialReport.Table
                        section={section}
                        currencies={report().currencies}
                        operatingCurrencies={report().operatingCurrencies}
                      />
                    )}
                  </For>
                </FinancialReport.Column>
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

export default TrialBalance;
