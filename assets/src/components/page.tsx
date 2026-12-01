import type { ParentComponent } from "solid-js";

const Root: ParentComponent = (props) => (
  <div class="flex-1 overflow-auto p-4">{props.children}</div>
);

const Loading = () => (
  <div class="flex items-center justify-center py-12" role="status" aria-label="Loading">
    <span class="loading loading-lg loading-spinner" />
  </div>
);

const Error = (props: { error: Error }) => (
  <div class="alert alert-error" role="alert">
    <span>Error: {props.error.message}</span>
  </div>
);

const Empty: ParentComponent = (props) => (
  <div class="py-12 text-center text-base-content/50">{props.children}</div>
);

/** What every page is laid out with, whatever it shows. */
export const Page = { Root, Loading, Error, Empty };
