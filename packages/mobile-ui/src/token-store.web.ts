import type { TokenStore } from "@gatepass/api-client";

let kept: string | null = null;

/** The apps run in a browser only for tests. Nothing outlives the page there. */
export const secureTokenStore: TokenStore = {
  get: async () => kept,
  set: async (token) => void (kept = token),
  clear: async () => void (kept = null),
};
