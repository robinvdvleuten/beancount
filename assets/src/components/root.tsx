import { type ParentComponent, For, Show, createEffect, createMemo } from "solid-js";
import { A, useCurrentMatches, useSearchParams } from "@solidjs/router";
import { withValuation } from "../lib/balances";
import { ledgerErrorCount, refetchLedgerErrors } from "../lib/errors";
import { meta } from "../lib/meta";
import { pages } from "../routes";
import { useReloadEvents } from "../hooks/useReloadEvents";
import DocumentCurrencyDollarIcon from "heroicons/24/solid/document-currency-dollar.svg?component-solid";

const Root: ParentComponent = (props) => {
  const matches = useCurrentMatches();
  const title = createMemo<string | undefined>(() =>
    matches()
      .map((m) => m.route.info?.title as string)
      .find(Boolean),
  );

  createEffect(() => {
    document.title = title() ? `${title()} - ${meta.title}` : meta.title;
  });

  // The reports' links carry the chosen valuation, so it survives moving
  // between them
  const [searchParams] = useSearchParams<{ valuation: string }>();
  const reportHref = (path: string) => withValuation(path, searchParams.valuation);

  // Every page shows whether the ledger has errors, so no report is read
  // from a broken ledger unawares
  useReloadEvents(refetchLedgerErrors);

  return (
    <div class="flex h-screen flex-col">
      <header class="flex items-center justify-between border-b border-base-300 px-6 py-2">
        <div class="flex items-center gap-3">
          <div class="text-primary">
            <DocumentCurrencyDollarIcon class="size-8" />
          </div>
          <h1 class="text-xl font-semibold">
            <span class="text-base-content/60">{meta.title}</span>
            <span class="px-2 text-base-content/40" aria-hidden="true">
              ›
            </span>
            {title()}
          </h1>
        </div>
      </header>

      <div class="flex flex-1 overflow-hidden">
        <aside class="w-56 border-r border-base-300 bg-base-200">
          <ul class="menu w-full px-0 [--menu-active-bg:var(--color-base-300)] [--menu-active-fg:var(--color-base-content)]">
            <For each={pages}>
              {({ path, info }) => (
                <Show when={!info.errors || ledgerErrorCount() > 0}>
                  <li>
                    <A
                      href={info.report ? reportHref(path) : path}
                      class="rounded-none"
                      classList={{ "text-error": info.errors }}
                      end
                    >
                      {info.title}
                      {info.errors && ` (${ledgerErrorCount()})`}
                    </A>
                  </li>
                </Show>
              )}
            </For>
          </ul>
        </aside>
        <main class="flex flex-1 flex-col overflow-hidden">{props.children}</main>
      </div>

      <footer class="flex items-center justify-between border-t border-base-300 px-6 py-2">
        <div class="text-xs text-base-content/70">
          {meta.version}
          {meta.commitSHA && ` (${meta.commitSHA})`}
          {meta.readOnly && " read-only mode"}
        </div>
      </footer>
    </div>
  );
};

export default Root;
