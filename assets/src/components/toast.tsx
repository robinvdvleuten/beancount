import type { ParentComponent } from "solid-js";
import { useFileChange } from "../hooks/useFileChange";

// A closed alert stays in the document, hidden, and CSS alone moves it in and
// out as its classes change.
const alertClass = (open: boolean) =>
  `alert transition transition-discrete duration-300 starting:translate-y-2.5 starting:scale-95 starting:opacity-0 ${
    open ? "" : "hidden translate-y-2.5 scale-95 opacity-0"
  }`;

/** A page's toasts, stacked in one corner and announced as they show. */
export const Toasts: ParentComponent = (props) => (
  <div class="toast toast-end" role="status" aria-live="polite">
    {props.children}
  </div>
);

interface ToastProps {
  open: boolean;
  /** The alert's own classes, such as its color */
  class: string;
}

export const Toast: ParentComponent<ToastProps> = (props) => (
  <div class={`${alertClass(props.open)} ${props.class}`}>
    <span>{props.children}</span>
  </div>
);

interface FileChangeToastProps {
  onReload: () => void;
  /** Whether a reload event changed what the page shows; every one does by default */
  changed?: () => boolean | Promise<boolean>;
}

// FileChangeToast offers to reload once the ledger's files changed outside
// the page.
export const FileChangeToast = (props: FileChangeToastProps) => {
  const fileChange = useFileChange(
    () => props.onReload(),
    () => props.changed?.() ?? true,
  );

  return (
    <button
      type="button"
      class={`${alertClass(fileChange.pendingReload())} cursor-pointer alert-info`}
      onClick={fileChange.reload}
    >
      <span>File changed — click to reload</span>
    </button>
  );
};
