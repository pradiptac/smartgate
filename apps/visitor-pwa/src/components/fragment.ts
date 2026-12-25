"use client";

import { useSyncExternalStore } from "react";

const onHashChange = (listen: () => void) => {
  window.addEventListener("hashchange", listen);
  return () => window.removeEventListener("hashchange", listen);
};

/** The key after the # of the address, which never leaves the browser with a page request. */
export const useFragment = () =>
  useSyncExternalStore(
    onHashChange,
    () => window.location.hash.slice(1),
    () => undefined,
  );
