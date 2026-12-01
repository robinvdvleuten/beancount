import { createSignal } from "solid-js";
import { useReloadEvents } from "./useReloadEvents";

/**
 * Tells when the ledger's files changed outside the page, so it can offer
 * to reload: pendingReload holds from a reload event that changed says
 * matters until reload, which calls onReload.
 */
export function useFileChange(onReload: () => void, changed: () => boolean | Promise<boolean>) {
  const [pendingReload, setPendingReload] = createSignal(false);

  useReloadEvents(async () => {
    if (await changed()) {
      setPendingReload(true);
    }
  });

  return {
    pendingReload,
    reload: () => {
      setPendingReload(false);
      onReload();
    },
  };
}
