import type { EditorView } from "@codemirror/view";
import type { Diagnostic } from "@codemirror/lint";
import type { EditorError } from "../types";

/** The errors in the file at filepath, each marking its whole line. */
export const errorsToDiagnostics = (
  errors: EditorError[],
  view: EditorView,
  filepath: string,
): Diagnostic[] => {
  const doc = view.state.doc;

  return errors.flatMap(({ type, message, position }) => {
    if (position?.filename !== filepath) return [];
    // The document may have lost lines since the server saw it
    const line = doc.line(Math.max(1, Math.min(position.line, doc.lines)));
    return [{ from: line.from, to: line.to, severity: "error", message, source: type }];
  });
};
