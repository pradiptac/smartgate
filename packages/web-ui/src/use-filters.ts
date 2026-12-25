"use client";

import { useSearchParams } from "next/navigation";

/** The filters are in the address, so going back to it returns to the same list. */
export function useFilters() {
  const params = useSearchParams();
  const set = (name: string, value: string) => {
    const next = new URLSearchParams(window.location.search);
    if (value) next.set(name, value);
    else next.delete(name);
    window.history.replaceState(null, "", `?${next}`);
  };
  return { get: (name: string) => params.get(name) ?? "", set };
}
