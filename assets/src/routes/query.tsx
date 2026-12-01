import {
  type Component,
  Match,
  Switch,
  createEffect,
  createResource,
  createSignal,
} from "solid-js";
import { useSearchParams } from "@solidjs/router";
import { type QueryFormat, runQuery } from "../lib/query";
import { Page } from "../components/page";
import { FileChangeToast, Toasts } from "../components/toast";

const Query: Component = () => {
  // The statement and format live in the URL (?q=&format=), so reloading or
  // sharing runs the same query
  const [searchParams, setSearchParams] = useSearchParams<{ q: string; format: string }>();
  const format = (): QueryFormat => (searchParams.format === "csv" ? "csv" : "text");
  const [text, setText] = createSignal("");

  // Keep the input in step with the URL, e.g. after the back button
  createEffect(() => setText(searchParams.q ?? ""));

  const [result, { refetch }] = createResource(
    () => (searchParams.q ? { query: searchParams.q, format: format() } : false),
    (source) => runQuery(source.query, source.format),
  );

  const run = () => {
    const query = text().trim();
    if (!query) return;
    if (query === searchParams.q) {
      void refetch();
    } else {
      setSearchParams({ q: query });
    }
  };

  return (
    <>
      <Page.Root>
        <form
          class="mb-4 flex flex-col gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            run();
          }}
        >
          <textarea
            aria-label="Query"
            class="textarea w-full font-mono text-sm"
            rows={4}
            placeholder="select account, sum(position) group by account"
            value={text()}
            onInput={(event) => setText(event.currentTarget.value)}
            onKeyDown={(event) => {
              if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
                event.preventDefault();
                run();
              }
            }}
          />
          <div class="flex items-center gap-2">
            <button type="submit" class="btn btn-primary btn-sm">
              Run
            </button>
            <select
              aria-label="Format"
              class="select w-auto select-sm"
              value={format()}
              onChange={(event) =>
                setSearchParams({ format: event.currentTarget.value === "csv" ? "csv" : undefined })
              }
            >
              <option value="text">Text</option>
              <option value="csv">CSV</option>
            </select>
            <span class="text-xs text-base-content/50">⌘/Ctrl + Enter to run</span>
          </div>
        </form>

        <Switch>
          <Match when={result.loading}>
            <Page.Loading />
          </Match>

          <Match when={result.error as Error | undefined}>
            {(error) => <Page.Error error={error()} />}
          </Match>

          {/* An empty result prints nothing as text, like bean-query */}
          <Match when={result() === ""}>
            <p class="text-sm text-base-content/50">No rows.</p>
          </Match>

          <Match when={result() !== undefined}>
            <pre
              aria-label="Query output"
              class="overflow-auto rounded-box bg-base-200 p-4 font-mono text-sm"
            >
              {result()}
            </pre>
          </Match>
        </Switch>
      </Page.Root>

      <Toasts>
        <FileChangeToast onReload={() => void refetch()} />
      </Toasts>
    </>
  );
};

export default Query;
