import { focusManager, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useEffect, useState, type ReactNode } from "react";
import { AppState } from "react-native";

import { ApiError } from "@gatepass/api-client";

/** The cache lives and dies with the session, so the next person never sees its data. */
export function SignedIn({ children }: { children: ReactNode }) {
  const [queries] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            // Repeating a refused request does not help.
            retry: (count, error) =>
              count < 2 &&
              !(error instanceof ApiError && error.status >= 400 && error.status < 500),
          },
        },
      }),
  );
  useEffect(() => {
    // Lists refresh when somebody returns to the app, and rest while it is in the background.
    const watch = AppState.addEventListener("change", (state) =>
      focusManager.setFocused(state === "active"),
    );
    return () => watch.remove();
  }, []);
  useEffect(() => () => queries.clear(), [queries]);
  return <QueryClientProvider client={queries}>{children}</QueryClientProvider>;
}
