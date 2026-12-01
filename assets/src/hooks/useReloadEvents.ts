import { createSignal, onCleanup, onMount } from "solid-js";
import { meta } from "../lib/meta";

// One connection serves every subscriber: a browser allows only a few per
// server over HTTP/1.1, and each one costs the server a goroutine.
const subscribers = new Set<() => void>();
let eventSource: EventSource | undefined;

const [connectionLost, setConnectionLost] = createSignal(false);

/** Whether the connection for the server's reload events is down. */
export { connectionLost };

const connect = () => {
  const source = new EventSource("/api/events");

  source.onmessage = (event: MessageEvent<string>) => {
    // The server greets each connection with "connected"; only "reload" means a change
    if (event.data === "reload") {
      subscribers.forEach((onReload) => onReload());
    }
  };
  source.onopen = () => setConnectionLost(false);
  // The browser reconnects by itself
  source.onerror = () => {
    console.warn("SSE connection lost, will reconnect...");
    setConnectionLost(true);
  };

  return source;
};

/**
 * Calls onReload each time the server reloads the ledger, while the
 * component lives. Connects only when the server watches the ledger's files.
 */
export function useReloadEvents(onReload: () => void) {
  onMount(() => {
    if (!meta.watching) {
      return;
    }

    subscribers.add(onReload);
    eventSource ??= connect();

    onCleanup(() => {
      subscribers.delete(onReload);
      if (subscribers.size === 0) {
        eventSource?.close();
        eventSource = undefined;
      }
    });
  });
}
