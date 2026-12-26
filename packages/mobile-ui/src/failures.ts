import { Platform } from "react-native";

import { createPublicClient, unwrap, type ClientType, type Schemas } from "@gatepass/api-client";

import { failureStore } from "./token-store";

export type Failure = Omit<Schemas["AppFailure"], "app" | "version" | "os" | "os_version">;

/** "at openVisit (address at index.android.bundle:1:18922)", or "openVisit@index.js:4:18922" */
const line = /^\s*(?:at (?:async )?)?([\w$.<>?]*)(?:@|\s*\()?.*?:(\d+):(\d+)\)?\s*$/;

/**
 * What a failure says about the code, and nothing else. A message can quote what somebody has
 * typed or seen, so it is left out.
 */
export function describeFailure(error: unknown, fatal: boolean): Failure {
  const known = error instanceof Error;
  const message = known ? error.message : "";
  const stack = (known && error.stack) || "";
  // The message comes first in a stack, and can have lines that look like code.
  const from = message ? stack.indexOf(message) + message.length : 0;
  const frames = stack
    .slice(from)
    .split("\n")
    .map((text) => line.exec(text))
    .filter((found) => found !== null)
    .slice(0, 30)
    .map(([, name = "", row, column]) => `${name.slice(0, 120)}@${row}:${column}`);
  const name = known && /^[A-Za-z]\w{0,59}$/.test(error.name) ? error.name : "Unknown";
  return { error: name, fatal, frames };
}

let remember: ((error: unknown, fatal: boolean) => void) | undefined;

/** Reports a failure that the app itself has caught. */
export const reportFailure = (error: unknown) => remember?.(error, false);

/**
 * Reports what makes the app fail. A failure that closes the app is kept and sent at the next start.
 * Failures of the phone's own code are not seen here: the stores collect those.
 */
export function watchForFailures(app: {
  baseUrl: string;
  clientType: Exclude<ClientType, "web">;
  version: string;
}) {
  const api = createPublicClient(app.baseUrl);
  const send = async (failure: Failure) => {
    const body = {
      ...failure,
      app: app.clientType,
      version: app.version,
      os: Platform.OS as "ios" | "android" | "web",
      os_version: String(Platform.Version ?? 0),
    };
    await unwrap(api.POST("/app-failures", { body }));
  };
  const sendKept = async () => {
    const kept = await failureStore.get();
    if (!kept) return;
    // Once is enough, also if the server does not want it.
    await failureStore.clear();
    await send(JSON.parse(kept) as Failure);
  };
  // Reporting must never be a failure of its own.
  const quietly = (work: Promise<unknown>) => void work.catch(() => undefined);

  remember = (error, fatal) => {
    const failure = describeFailure(error, fatal);
    if (fatal) failureStore.keep(JSON.stringify(failure));
    else quietly(send(failure));
  };
  quietly(sendKept());

  if (Platform.OS === "web") return;
  const before = ErrorUtils.getGlobalHandler();
  ErrorUtils.setGlobalHandler((error: unknown, fatal?: boolean) => {
    try {
      remember?.(error, fatal ?? false);
    } finally {
      before(error, fatal);
    }
  });
}
