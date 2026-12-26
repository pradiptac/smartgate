import type { TokenStore } from "@gatepass/api-client";

/** The apps run in a browser only for tests. Nothing outlives the page there. */
function memory(): TokenStore {
  let kept: string | null = null;
  return {
    get: async () => kept,
    set: async (token) => void (kept = token),
    clear: async () => void (kept = null),
  };
}

export const secureTokenStore = memory();
export const secureDeviceStore = memory();

/** Nothing closes the page, so there is nothing to keep. */
export const failureStore = {
  get: async (): Promise<string | null> => null,
  clear: async () => undefined,
  keep: (_failure: string) => undefined,
};
