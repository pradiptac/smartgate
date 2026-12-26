import { createContext, use, useEffect, useSyncExternalStore, type ReactNode } from "react";

import type { Session, SessionStatus } from "./session";

const SessionContext = createContext<Session | null>(null);

export function SessionProvider({
  session,
  fresh = false,
  children,
}: {
  session: Session;
  /** Somebody is about to sign in, so do not look for an earlier session. */
  fresh?: boolean;
  children: ReactNode;
}) {
  useEffect(() => void (fresh || session.restore()), [session, fresh]);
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
