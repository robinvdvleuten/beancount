import {
  type Component,
  createResource,
  createSignal,
  createEffect,
  Switch,
  Match,
  Show,
  For,
  on,
  onCleanup,
  onMount,
} from "solid-js";
import { useSearchParams } from "@solidjs/router";
import ArrowDownTrayIcon from "heroicons/24/solid/arrow-down-tray.svg?component-solid";
import ChevronDownIcon from "heroicons/24/solid/chevron-down.svg?component-solid";
import type { AccountInfo, SourceResponse } from "../types";
import EditorComp from "../components/editor";
import { Page } from "../components/page";
import { FileChangeToast, Toast, Toasts } from "../components/toast";
import { connectionLost, useReloadEvents } from "../hooks/useReloadEvents";
import { useToast } from "../hooks/useToast";
import { HTTPError, getJSON, jsonBody, latest } from "../lib/api";
import { ledgerErrors, relativePath, setLedgerErrors } from "../lib/errors";
import { meta } from "../lib/meta";

// The server answers an empty filepath with the root file
const fetchSource = (filepath: string) =>
  getJSON<SourceResponse>(`/api/source?${new URLSearchParams({ filepath })}`);

const fetchAccounts = () => getJSON<{ accounts: AccountInfo[] }>("/api/accounts");

const Editor: Component = () => {
  // ?file= and ?line= open the editor at a line, such as an error's
  const [searchParams] = useSearchParams<{ file?: string; line?: string }>();

  // The file to show, the root while undefined
  const [selectedFile, setSelectedFile] = createSignal(searchParams.file);
  const [source, { mutate, refetch }] = createResource(() => selectedFile() ?? "", fetchSource);
  const [accounts, { refetch: refetchAccounts }] = createResource(fetchAccounts);

  // Unsaved changes, undefined while the source is as fetched or saved
  const [editedSource, setEditedSource] = createSignal<string>();
  const [saveError, setSaveError] = createSignal<Error>();
  const [saving, setSaving] = createSignal(false);

  // From the ledger's errors first, which still answer when this file's
  // source does not
  const files = () => (latest(ledgerErrors) ?? latest(source))?.files;
  const currentFile = () => selectedFile() ?? files()?.root;
  const currentSource = () => editedSource() ?? latest(source)?.source;
  const allFiles = () => {
    const known = files();
    return known ? [known.root, ...known.includes] : [];
  };
  const fileLabel = (filepath: string | undefined) =>
    filepath ? relativePath(filepath, files()?.root ?? "") : "...";

  // The requested line, while its file is the one shown
  const requestedLine = () => {
    const line = Number(searchParams.line);
    return Number.isInteger(line) && currentFile() === (searchParams.file ?? files()?.root)
      ? line
      : undefined;
  };

  const discardEdits = () => {
    setEditedSource(undefined);
    setSaveError(undefined);
  };

  let fileDropdown: HTMLDetailsElement | undefined;
  const closeFileDropdown = () => {
    if (fileDropdown) fileDropdown.open = false;
  };

  const selectFile = (filepath: string | undefined) => {
    if ((filepath ?? files()?.root) !== currentFile()) {
      setSelectedFile(filepath);
      discardEdits();
    }
    closeFileDropdown();
  };

  // Follow a link to another file while the editor is open
  createEffect(on(() => searchParams.file, selectFile, { defer: true }));

  // A <details> closes only by its summary, so a click elsewhere closes it here
  const closeFileDropdownFromOutside = (event: PointerEvent) => {
    if (event.target instanceof Node && !fileDropdown?.contains(event.target)) {
      closeFileDropdown();
    }
  };
  onMount(() => document.addEventListener("pointerdown", closeFileDropdownFromOutside));
  onCleanup(() => document.removeEventListener("pointerdown", closeFileDropdownFromOutside));

  const saveToast = useToast();

  // A change to any file may have opened accounts
  useReloadEvents(() => void refetchAccounts());

  let conflictDialog: HTMLDialogElement | undefined;
  let lastSave: Promise<void> = Promise.resolve();

  // The server refuses a save over a file that changed since it was fetched,
  // unless forced
  const save = async (force: boolean) => {
    const file = currentFile();
    const sent = currentSource();
    setSaveError(undefined);
    setSaving(true);
    try {
      const saved = await getJSON<SourceResponse>(
        "/api/source",
        jsonBody("PUT", {
          filepath: file,
          source: sent,
          fingerprint: latest(source)?.fingerprint,
          force,
        }),
      );

      // These are the ledger's, whichever file is shown by now
      setLedgerErrors(saved);
      saveToast.show();
      void refetchAccounts();
      if (file === currentFile()) {
        mutate(saved);
        // What was typed while the save was under way is still unsaved
        if (editedSource() === sent) setEditedSource(undefined);
      }
    } catch (error) {
      if (file !== currentFile()) {
        // Its edits went when the file was switched away from
      } else if (error instanceof HTTPError && error.status === 409) {
        conflictDialog?.showModal();
      } else {
        setSaveError(error as Error);
      }
    } finally {
      setSaving(false);
    }
  };

  const canSave = () => !meta.readOnly && !saving() && !source.loading && !source.error;

  const requestSave = (force: boolean) => {
    if (canSave()) lastSave = save(force);
  };

  // The server's watcher reports the editor's own saves too, so a reload
  // event counts only when the file on disk is no longer the one loaded.
  const changedOutside = async () => {
    const file = selectedFile();
    const fingerprint = await fetchSource(file ?? "").then(
      (current) => current.fingerprint,
      () => undefined,
    );
    // A save under way answers with the fingerprint this one is compared to
    await lastSave;
    return file === selectedFile() && fingerprint !== latest(source)?.fingerprint;
  };

  return (
    <>
      <div class="navbar min-h-0 border-b border-base-300 bg-base-100 px-4 py-2">
        <div class="navbar-start">
          <Show
            when={files()?.includes.length}
            fallback={
              <span class="text-sm text-base-content/70" aria-label="Current file">
                {fileLabel(currentFile())}
              </span>
            }
          >
            <details ref={(el) => (fileDropdown = el)} class="dropdown">
              <summary class="btn gap-1 btn-ghost px-2 btn-sm" aria-label="Select file">
                {fileLabel(currentFile())}
                <ChevronDownIcon class="size-3" />
              </summary>
              <ul class="menu dropdown-content z-10 w-64 rounded-box bg-base-100 p-2 shadow-lg">
                <For each={allFiles()}>
                  {(filepath) => (
                    <li>
                      <a
                        class={filepath === currentFile() ? "active" : ""}
                        onClick={() => selectFile(filepath)}
                      >
                        {fileLabel(filepath)}
                      </a>
                    </li>
                  )}
                </For>
              </ul>
            </details>
          </Show>
        </div>

        <div class="navbar-end">
          <button class="btn btn-sm" onClick={() => requestSave(false)} disabled={!canSave()}>
            <ArrowDownTrayIcon class="size-4" />
            Save
          </button>
        </div>
      </div>

      <Show when={saveError()}>
        {(error) => (
          <div class="px-6 pt-6">
            <Page.Error error={error()} />
          </div>
        )}
      </Show>

      <div class="flex-1 overflow-auto">
        <Switch>
          <Match when={source.loading}>
            <Page.Loading />
          </Match>

          <Match when={source.error as Error | undefined}>
            {(error) => (
              <div class="p-6">
                <Page.Error error={error()} />
              </div>
            )}
          </Match>

          <Match when={latest(source)}>
            {(loaded) => (
              <EditorComp
                value={editedSource() ?? loaded().source}
                errors={latest(ledgerErrors)?.errors ?? []}
                accounts={latest(accounts)?.accounts ?? []}
                filepath={selectedFile() ?? loaded().files.root}
                line={requestedLine()}
                onChange={setEditedSource}
                onSaveRequest={() => requestSave(false)}
              />
            )}
          </Match>
        </Switch>
      </div>

      <Toasts>
        <Toast open={saveToast.visible()} class="alert-success">
          File saved
        </Toast>
        <FileChangeToast
          changed={changedOutside}
          onReload={() => {
            void refetch();
            discardEdits();
          }}
        />
        <Toast open={connectionLost()} class="alert-warning">
          Connection lost. Reconnecting...
        </Toast>
      </Toasts>

      <dialog ref={(el) => (conflictDialog = el)} class="modal">
        <div class="modal-box">
          <h3 class="text-lg font-bold">File Changed</h3>
          <p class="py-4">This file was modified externally. Overwrite with your changes?</p>
          <div class="modal-action">
            <button class="btn" onClick={() => conflictDialog?.close()}>
              Cancel
            </button>
            <button
              class="btn btn-warning"
              onClick={() => {
                conflictDialog?.close();
                requestSave(true);
              }}
            >
              Overwrite
            </button>
          </div>
        </div>
        <form method="dialog" class="modal-backdrop">
          <button>close</button>
        </form>
      </dialog>
    </>
  );
};

export default Editor;
