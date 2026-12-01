import type { Metadata } from "../types";

declare global {
  interface Window {
    __metadata: Metadata;
  }
}

// The server writes the metadata into index.html on each request; the Vite
// dev server writes its own (vite.config.ts).
export const meta = window.__metadata;
