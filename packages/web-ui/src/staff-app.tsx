"use client";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";

import { ApiError, Session } from "@gatepass/api-client";
import { SessionProvider, useSession } from "@gatepass/api-client/react";

import { Button } from "./controls";
import { PassCard } from "./pass-card";
import { SignIn, type StaffAppName } from "./sign-in";

/** Shows its children to people who are signed in, and the sign-in pages to others. */
export function StaffApp({ app, children }: { app: StaffAppName; children: ReactNode }) {
  const [session] = useState(() => new Session({ baseUrl: "/api/v1", clientType: "web" }));
  return (
    <SessionProvider session={session}>
      <Gate app={app}>{children}</Gate>
    </SessionProvider>
  );
}

function Gate({ app, children }: { app: StaffAppName; children: ReactNode }) {
  const { session, status } = useSession();
  if (status === "restoring") return <p className="p-8 text-muted">Opening GatePass</p>;
  if (status === "offline") {
    return (
      <PassCard issuer={`GatePass ${app}`} title="GatePass can't be reached">
        <p>Check your connection. You are still signed in.</p>
        <div className="mt-6 grid">
          <Button onClick={() => void session.restore()}>Try again</Button>
        </div>
      </PassCard>
    );
  }
  if (status !== "signed_in") return <SignIn app={app} />;
  return <SignedIn>{children}</SignedIn>;
}

/** The cache lives and dies with the session, so the next person never sees its data. */
function SignedIn({ children }: { children: ReactNode }) {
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
  return <QueryClientProvider client={queries}>{children}</QueryClientProvider>;
}
