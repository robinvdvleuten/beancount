import { type Component, For, Match, Switch } from "solid-js";
import { A } from "@solidjs/router";
import { Page } from "../components/page";
import { latest } from "../lib/api";
import { editorHref, ledgerErrors, relativePath } from "../lib/errors";

// Errors lists the ledger's errors, each with a link to its line in the
// editor.
const Errors: Component = () => {
  return (
    <Page.Root>
      <Switch>
        <Match when={ledgerErrors.loading && !latest(ledgerErrors)}>
          <Page.Loading />
        </Match>
        <Match when={ledgerErrors.error as Error | undefined}>
          {(error) => <Page.Error error={error()} />}
        </Match>
        <Match when={latest(ledgerErrors)?.errors.length === 0}>
          <Page.Empty>The ledger has no errors.</Page.Empty>
        </Match>
        <Match when={latest(ledgerErrors)}>
          {(data) => (
            <ul class="flex flex-col gap-3" aria-label="Ledger errors">
              <For each={data().errors}>
                {(error) => (
                  <li class="rounded-box border border-base-300 bg-base-100 p-3 sm:p-4">
                    {error.position && (
                      <A
                        href={editorHref(error.position)}
                        class="link font-mono text-sm break-all link-primary"
                      >
                        {relativePath(error.position.filename, data().files.root)}:
                        {error.position.line}
                      </A>
                    )}
                    <p class="mt-1 text-sm break-words whitespace-pre-wrap">{error.message}</p>
                  </li>
                )}
              </For>
            </ul>
          )}
        </Match>
      </Switch>
    </Page.Root>
  );
};

export default Errors;
