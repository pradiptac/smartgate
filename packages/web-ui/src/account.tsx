"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState, type ReactNode } from "react";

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
  /** Who may open it: people with this, or with one of these. Everyone if it is left out. */
  permission?: string | string[];
  /** Pages with a group stand in a column at the side, under this heading. */
  group?: string;
  /** Not in the navigation. The permission still counts. */
  unlisted?: boolean;
  /** Shows how many notifications are new. */
  counts?: boolean;
}

/** Asks for the newest notifications, if the app has a page for them. */
function useNews(wanted: boolean) {
  const { session } = useSession();
  const news = useQuery({
    queryKey: ["unread"],
    queryFn: () => unwrap(session.api.GET("/employee/notifications")),
    refetchInterval: 20_000,
    enabled: wanted,
  });
  const alert = news.data?.items.find(({ type }) => type === "emergency" || type === "all_clear");
  return {
    unread: news.data?.unread ?? 0,
    // An alarm stays in sight until somebody has opened the page about it.
    alarm: alert?.type === "emergency" && !alert.read_at ? alert : undefined,
  };
}

/** The page whose address is the longest that leads to this one. */
export const pageAt = (pages: Destination[], pathname: string) =>
  pages
    .filter(({ href }) => pathname === href || (href !== "/" && pathname.startsWith(`${href}/`)))
    .sort((a, b) => b.href.length - a.href.length)[0];

/** The frame around every page, and the page itself. */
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
  const can = useCan();
  const pathname = usePathname();
  const signOut = useAction(() => session.signOut());
  const [menu, setMenu] = useState(false);
  const inbox = pages.find(({ counts }) => counts);
  const { unread, alarm } = useNews(Boolean(inbox));
  const mayOpen = ({ permission }: Destination) =>
    !permission || [permission].flat().some((one) => can(one));
  const listed = pages.filter((page) => !page.unlisted && mayOpen(page));
  const page = pageAt(pages, pathname);
  const here = pageAt(listed, pathname);
  const groups = [...new Set(listed.map(({ group }) => group))];
  const column = pages.some(({ group }) => group);
  const links = (group?: string) =>
    listed
      .filter((one) => one.group === group)
      .map(({ href, label, counts }) => (
        <li key={href}>
          <Link
            href={href}
            onClick={() => setMenu(false)}
            aria-current={href === here?.href ? "page" : undefined}
            className={`flex min-h-11 items-center px-3 aria-[current=page]:font-semibold ${
              column
                ? "border-l-4 border-transparent hover:bg-green-soft aria-[current=page]:border-strap aria-[current=page]:bg-card lg:min-h-9"
                : "underline-offset-8 hover:underline aria-[current=page]:underline aria-[current=page]:decoration-strap aria-[current=page]:decoration-4"
            }`}
          >
            {label}
            {counts && unread > 0 && (
              <span className="ml-2 rounded-full bg-strap px-2 text-sm font-semibold text-ink tabular-nums">
                {unread}
                <span className="sr-only"> new</span>
              </span>
            )}
          </Link>
        </li>
      ));
  return (
    <>
      <header className="border-b border-line bg-card print:hidden">
        <div
          className={`mx-auto flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3 ${column ? "max-w-7xl" : "max-w-5xl"}`}
        >
          <p className="flex items-center gap-3 font-semibold">
            <span aria-hidden className="h-7 w-2.5 rounded-sm bg-strap" />
            {me.data ? me.data.tenant.name : "GatePass"}
            <span className="font-normal text-muted">{app}</span>
          </p>
          {!column && listed.length > 0 && (
            <nav aria-label="Main" className="order-last w-full sm:order-none sm:mr-auto sm:w-auto">
              <ul className="-mx-3 flex flex-wrap">{links()}</ul>
            </nav>
          )}
          <div className="flex gap-3">
            {column && (
              <Button
                look="quiet"
                className="lg:hidden"
                aria-expanded={menu}
                aria-controls="main-navigation"
                onClick={() => setMenu(!menu)}
              >
                Menu
              </Button>
            )}
            <Button look="quiet" busy={signOut.busy} onClick={() => void signOut.run()}>
              Sign out
            </Button>
          </div>
        </div>
      </header>
      {inbox && alarm && pathname !== inbox.href && (
        <div role="alert" className="bg-danger py-3 text-card print:hidden">
          <p className={`mx-auto px-4 ${column ? "max-w-7xl" : "max-w-5xl"}`}>
            <strong>{alarm.title}.</strong> {alarm.body}{" "}
            <Link href={inbox.href} className="font-semibold underline underline-offset-4">
              Open notifications
            </Link>
          </p>
        </div>
      )}
      <div className={column ? "mx-auto max-w-7xl lg:flex" : "mx-auto max-w-5xl"}>
        {column && (
          <nav
            id="main-navigation"
            aria-label="Main"
            className={`${menu ? "block" : "hidden"} shrink-0 border-b border-line px-1 py-5 lg:block lg:w-60 lg:border-b-0 lg:pt-10 print:hidden`}
          >
            {groups.map((group) => (
              <div key={group ?? ""} className="mb-5">
                {group && (
                  <p id={`group-${group}`} className="px-4 pb-1 text-sm text-muted">
                    {group}
                  </p>
                )}
                <ul aria-labelledby={group && `group-${group}`}>{links(group)}</ul>
              </div>
            ))}
          </nav>
        )}
        <main className="min-w-0 grow px-4 py-10 print:p-0">
          {!page?.permission || (me.data && mayOpen(page)) ? (
            children
          ) : me.data ? (
            <NotAllowed page={page} />
          ) : me.error ? (
            <Problem error={me.error} />
          ) : (
            <p className="text-muted">Loading</p>
          )}
        </main>
      </div>
    </>
  );
}

/** For somebody who follows a link to a page that their roles do not open. The server
 * refuses the data in any case. */
const NotAllowed = ({ page }: { page: Destination }) => (
  <>
    <h1 className="text-4xl">You can’t open this page</h1>
    <p className="mt-3 max-w-prose">
      Your roles don’t include “{page.label}”. If you need it, ask an administrator of your
      organization.
    </p>
  </>
);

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
