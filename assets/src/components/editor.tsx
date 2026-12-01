import { createEffect, onCleanup, onMount, on } from "solid-js";
import { indentWithTab } from "@codemirror/commands";
import { linter, lintGutter } from "@codemirror/lint";
import { EditorState, StateEffect, type Extension } from "@codemirror/state";
import { EditorView, type ViewUpdate, keymap, lineNumbers } from "@codemirror/view";
import type { AccountInfo, EditorError } from "../types";
import { accountCompletion } from "../codemirror/autocomplete";
import { errorsToDiagnostics } from "../codemirror/error-diagnostics";
import { beancount } from "../codemirror/language";
import { editorTheme, beancountSyntaxHighlighting } from "../codemirror/theme";

interface EditorProps {
  value: string;
  errors: EditorError[];
  accounts: AccountInfo[];
  filepath: string;
  /** A line to scroll to and select once the document holding it shows */
  line: number | undefined;
  onChange: (value: string) => void;
  onSaveRequest: () => void;
}

const Editor = (props: EditorProps) => {
  let parent: HTMLDivElement | undefined;
  let view: EditorView | undefined;

  const diagnostics = (view: EditorView) => errorsToDiagnostics(props.errors, view, props.filepath);
  const reportChange = (update: ViewUpdate) => {
    if (update.docChanged) props.onChange(update.state.doc.toString());
  };

  const extensions = (): Extension[] => [
    lineNumbers(),
    beancount(),
    beancountSyntaxHighlighting,
    editorTheme,
    linter(diagnostics),
    lintGutter(),
    accountCompletion(props.accounts),
    keymap.of([
      indentWithTab,
      {
        key: "Mod-s",
        run: () => {
          props.onSaveRequest();
          return true;
        },
      },
    ]),
    EditorView.updateListener.of(reportChange),
  ];

  onMount(() => {
    view = new EditorView({
      parent,
      state: EditorState.create({ doc: props.value, extensions: extensions() }),
    });
    onCleanup(() => view?.destroy());
  });

  // Follow a value set from outside, such as a reloaded file
  createEffect(() => {
    if (!view) return;
    const current = view.state.doc.toString();
    if (props.value !== current) {
      view.dispatch({ changes: { from: 0, to: current.length, insert: props.value } });
    }
  });

  // Reveal the requested line once per file and line, after the document
  // holding it is shown
  let revealed: string | undefined;
  createEffect(() => {
    const line = props.line;
    const key = `${props.filepath}:${line}`;
    if (!view || line === undefined || key === revealed) return;
    if (line < 1 || line > view.state.doc.lines) return;
    const target = view.state.doc.line(line);
    view.dispatch({
      selection: { anchor: target.from, head: target.to },
      effects: EditorView.scrollIntoView(target.from, { y: "center" }),
    });
    view.focus();
    revealed = key;
  });

  // CodeMirror lints again only for a new linter, and takes the accounts
  // once, so new errors or accounts need the extensions built again
  createEffect(
    on(
      () => [props.errors, props.filepath, props.accounts],
      () => view?.dispatch({ effects: StateEffect.reconfigure.of(extensions()) }),
      { defer: true },
    ),
  );

  return <div ref={(el) => (parent = el)} class="h-full" />;
};

export default Editor;
