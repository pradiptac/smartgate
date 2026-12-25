"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

import { Button, Problem } from "./controls";
import { useAction } from "./use-action";

export function useMe() {
  const { session } = useSession();
  return useQuery({ queryKey: ["me"], queryFn: () => unwrap(session.api.GET("/auth/me")) });
}

/** Whether to offer an action. The server decides again when it is used. */
export function useCan() {
  const me = useMe();
  return (permission: string) => me.data?.permissions.includes(permission) ?? false;
}

const devices = {
  web: "Browser",
  employee_mobile: "Employee app",
  security_mobile: "Security app",
};

export interface Destination {
  href: string;
  label: string;
  /** Leave it out for pages that everyone may open. */
  permission?: string;
}

/** The bar above every page, and the page itself. */
export function StaffPage({
  app,
  pages = [],
  children,
}: {
  app: string;
  pages?: Destination[];
  children: ReactNode;
}) {
  const { session } = useSession();
  const me = useMe();
  const pathname = usePathname();
  const signOut = useAction(() => session.signOut());
  const allowed = pages.filter(
    (page) => !page.permission || me.data?.permissions.includes(page.permission),
  );
  return (
    <>
      <header className="border-b border-line bg-card print:hidden">
        <div className="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3">
          <p className="flex items-center gap-3 font-semibold">
            <span aria-hidden className="h-7 w-2.5 rounded-sm bg-strap" />
            {me.data ? me.data.tenant.name : "GatePass"}
            <span className="font-normal text-muted">{app}</span>
          </p>
          {allowed.length > 0 && (
            <nav aria-label="Main" className="order-last w-full sm:order-none sm:mr-auto sm:w-auto">
              <ul className="-mx-3 flex flex-wrap">
                {allowed.map(({ href, label }) => {
                  const here = href === "/" ? pathname === href : pathname.startsWith(href);
                  return (
                    <li key={href}>
                      <Link
                        href={href}
                        aria-current={here ? "page" : undefined}
                        className="flex min-h-11 items-center px-3 underline-offset-8 hover:underline aria-[current=page]:font-semibold aria-[current=page]:underline aria-[current=page]:decoration-strap aria-[current=page]:decoration-4"
                      >
                        {label}
                      </Link>
                    </li>
                  );
                })}
              </ul>
            </nav>
          )}
          <Button look="quiet" busy={signOut.busy} onClick={() => void signOut.run()}>
            Sign out
          </Button>
        </div>
      </header>
      <main className="mx-auto max-w-5xl px-4 py-10 print:p-0">{children}</main>
    </>
  );
}

/** Who is signed in, what they may do, and where else they are signed in. */
export function Account() {
  const me = useMe();
  return (
    <>
      <Problem error={me.error} />
      {me.isPending && <p className="text-muted">Loading your account</p>}
      {me.data && (
        <>
          <h1 className="text-4xl">{me.data.display_name}</h1>
          <p className="mt-2 text-lg text-muted">
            {me.data.roles.map((role) => role.name).join(", ") ||
              "No role yet. Ask an administrator."}
          </p>
          <SignedInDevices />
        </>
      )}
    </>
  );
}

function SignedInDevices() {
  const { session } = useSession();
  const queries = useQueryClient();
  const list = useQuery({
    queryKey: ["sessions"],
    queryFn: () => unwrap(session.api.GET("/auth/sessions")),
  });
  const end = useAction(async (id: string) => {
    await unwrap(session.api.DELETE("/auth/sessions/{id}", { params: { path: { id } } }));
    await queries.invalidateQueries({ queryKey: ["sessions"] });
  });
  return (
    <section aria-labelledby="devices" className="mt-12">
      <h2 id="devices" className="text-xl">
        Where you&apos;re signed in
      </h2>
      <p className="mt-1 text-muted">
        Sign out anything you don&apos;t recognize, then change your password.
      </p>
      <div className="mt-4">
        <Problem error={list.error ?? end.error} />
      </div>
      <ul className="mt-4 divide-y divide-line border-y border-line">
        {list.data?.items.map((item) => (
          <li
            key={item.id}
            className="flex min-h-18 flex-wrap items-center justify-between gap-3 py-3"
          >
            <div>
              <p className="font-semibold">
                {devices[item.client_type]}
                {item.current && <span className="font-normal text-green"> (this one)</span>}
              </p>
              <p className="text-sm text-muted">
                Last used {new Date(item.last_seen_at).toLocaleString()}
                {item.ip_address && ` from ${item.ip_address}`}
              </p>
            </div>
            {!item.current && (
              <Button look="quiet" busy={end.busy} onClick={() => void end.run(item.id)}>
                Sign out
              </Button>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
