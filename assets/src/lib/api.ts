import type { Resource } from "solid-js";

/** A response the server answered with an error status. */
export class HTTPError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

/** Fetches url as JSON, failing with what the server said went wrong. */
export const getJSON = async <T>(url: string, init?: RequestInit): Promise<T> => {
  const response = await fetch(url, init);
  if (!response.ok) {
    throw new HTTPError(response.status, (await response.text()).trim() || response.statusText);
  }
  return (await response.json()) as T;
};

/** A JSON request body for getJSON's init. */
export const jsonBody = (method: string, body: unknown): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

// Reading `.latest` of a resource that failed throws its error, so this
// answers undefined then.
export const latest = <T>(resource: Resource<T>): T | undefined =>
  resource.error ? undefined : resource.latest;
