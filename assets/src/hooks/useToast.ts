import { createSignal, onCleanup } from "solid-js";

const TOAST_DISPLAY_MS = 3000;

/** A toast's visibility, which show turns on for a few seconds. */
export function useToast() {
  const [visible, setVisible] = createSignal(false);
  let hideTimeout: number | undefined;

  onCleanup(() => clearTimeout(hideTimeout));

  return {
    visible,
    show: () => {
      clearTimeout(hideTimeout);
      setVisible(true);
      hideTimeout = window.setTimeout(() => setVisible(false), TOAST_DISPLAY_MS);
    },
  };
}
