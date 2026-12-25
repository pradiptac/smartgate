import { createContext, use, useEffect, useSyncExternalStore, type ReactNode } from "react";

import type { Session, SessionStatus } from "./session";

const SessionContext = createContext<Session | null>(null);

export function SessionProvider({ session, children }: { session: Session; children: ReactNode }) {
  useEffect(() => void session.restore(), [session]);
  return <SessionContext value={session}>{children}</SessionContext>;
}

/** What the server renders. */
const restoring = (): SessionStatus => "restoring";

export function useSession(): { session: Session; status: SessionStatus } {
  const session = use(SessionContext);
  if (!session) throw new Error("useSession needs a SessionProvider above it");
  const status = useSyncExternalStore(session.subscribe, session.getStatus, restoring);
  return { session, status };
}
