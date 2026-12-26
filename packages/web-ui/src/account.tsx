"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { LogOut, Menu, X } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState, type ReactNode } from "react";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

import { Button, Problem } from "./controls";
import { ListState, PageLoading, Portrait } from "./ui";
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
  icon?: ReactNode;
  /** Who may open it: people with this, or with one of these. Everyone if it is left out. */
  permission?: string | string[];
  /** Pages with a group stand together under this heading. */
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
  const links = (group?: string) =>
    listed
      .filter((one) => one.group === group)
      .map(({ href, label, icon, counts }) => (
        <li key={href}>
          <Link
            href={href}
            onClick={() => setMenu(false)}
            aria-current={href === here?.href ? "page" : undefined}
            className="relative flex min-h-11 items-center gap-3 rounded-lg px-3 text-card/85 hover:bg-card/10 hover:text-card focus-visible:outline-strap aria-[current=page]:bg-card aria-[current=page]:font-semibold aria-[current=page]:text-green-dark aria-[current=page]:before:absolute aria-[current=page]:before:inset-y-2 aria-[current=page]:before:-left-3 aria-[current=page]:before:w-1.5 aria-[current=page]:before:rounded-r-sm aria-[current=page]:before:bg-strap lg:min-h-9 [&>svg]:size-4.5 [&>svg]:shrink-0"
          >
            {icon}
            {label}
            {counts && unread > 0 && (
              <span className="ml-auto rounded-full bg-strap px-2 text-sm font-semibold text-ink tabular-nums">
                {unread}
                <span className="sr-only"> new</span>
              </span>
            )}
          </Link>
        </li>
      ));
  return (
    // On a wide screen the name of the organization stands above the navigation, and the person
    // above the page. On a narrow one they share a bar, and the navigation opens below it.
    <div className="min-h-dvh lg:grid lg:grid-cols-[16rem_minmax(0,1fr)] lg:grid-rows-[auto_1fr] print:block">
      <header className="flex items-center justify-between gap-3 bg-green-dark px-4 py-2.5 lg:contents print:hidden">
        <div className="flex min-w-0 items-center gap-3 text-card lg:bg-green-dark lg:px-6 lg:pt-6 lg:pb-4">
          <span aria-hidden className="h-9 w-2.5 shrink-0 rounded-sm bg-strap" />
          <p className="min-w-0 leading-tight">
            <span className="block truncate font-semibold">
              {me.data ? me.data.tenant.name : "GatePass"}
            </span>
            <span className="block text-sm text-card/80">{app}</span>
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-2 lg:justify-end lg:gap-4 lg:border-b lg:border-line lg:bg-card lg:px-8 lg:py-2.5">
          {me.data && (
            <div className="hidden items-center gap-3 lg:flex">
              <Portrait
                visitor={{ full_name: me.data.display_name }}
                round
                className="size-9 text-sm"
              />
              <p className="max-w-60 truncate font-semibold">{me.data.display_name}</p>
            </div>
          )}
          <Button
            look="quiet"
            busy={signOut.busy}
            onClick={() => void signOut.run()}
            className="max-lg:px-3"
          >
            <LogOut aria-hidden className="max-sm:hidden" />
            Sign out
          </Button>
          {listed.length > 0 && (
            <Button
              look="quiet"
              className="max-lg:px-3 lg:hidden"
              aria-expanded={menu}
              aria-controls="main-navigation"
              onClick={() => setMenu(!menu)}
            >
              {menu ? <X aria-hidden /> : <Menu aria-hidden />}
              Menu
            </Button>
          )}
        </div>
      </header>
      <nav
        id="main-navigation"
        aria-label="Main"
        className={`${menu ? "block" : "hidden"} bg-green-dark lg:block print:hidden`}
      >
        <div className="px-3 pt-1 pb-6 lg:sticky lg:top-0 lg:max-h-dvh lg:overflow-y-auto">
          {groups.map((group) => (
            <div key={group ?? ""} className="mb-4">
              {group && (
                <p id={`group-${group}`} className="px-3 pt-1 pb-1 text-sm text-card/75">
                  {group}
                </p>
              )}
              <ul aria-labelledby={group && `group-${group}`} className="grid gap-0.5">
                {links(group)}
              </ul>
            </div>
          ))}
        </div>
      </nav>
      <div className="min-w-0">
        {inbox && alarm && pathname !== inbox.href && (
          <div role="alert" className="bg-danger px-4 py-3 text-card sm:px-8 print:hidden">
            <p>
              <strong>{alarm.title}.</strong> {alarm.body}{" "}
              <Link
                href={inbox.href}
                className="font-semibold underline underline-offset-4 focus-visible:outline-card"
              >
                Open notifications
              </Link>
            </p>
          </div>
        )}
        <main className="mx-auto max-w-6xl px-4 py-8 sm:px-8 sm:py-10 print:p-0">
          {!page?.permission || (me.data && mayOpen(page)) ? (
            children
          ) : me.data ? (
            <NotAllowed page={page} />
          ) : me.error ? (
            <Problem error={me.error} />
          ) : (
            <PageLoading />
          )}
        </main>
      </div>
    </div>
  );
}

/** For somebody who follows a link to a page that their roles do not open. The server
 * refuses the data in any case. */
const NotAllowed = ({ page }: { page: Destination }) => (
  <>
    <h1 className="text-3xl">You can’t open this page</h1>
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
      {me.isPending && <PageLoading>Loading your account</PageLoading>}
      {me.data && (
        <>
          <h1 className="text-3xl">{me.data.display_name}</h1>
          <p className="mt-1 text-lg text-muted">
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
    <section aria-labelledby="devices" className="mt-10">
      <h2 id="devices" className="text-xl">
        Where you&apos;re signed in
      </h2>
      <p className="mt-1 text-muted">
        Sign out anything you don&apos;t recognize, then change your password.
      </p>
      <div className="mt-4">
        <Problem error={list.error ?? end.error} />
      </div>
      <ListState loading={list.isPending && "Loading devices"} />
      <ul className={list.data ? "rows mt-4" : undefined}>
        {list.data?.items.map((item) => (
          <li
            key={item.id}
            className="flex min-h-18 flex-wrap items-center justify-between gap-3 px-4 py-3"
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
