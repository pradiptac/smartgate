"use client";

import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { CalendarDays, Handshake } from "lucide-react";
import Link from "next/link";
import { useState, type ReactNode } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  answerBy,
  Button,
  buttonLook,
  Dialog,
  identityStates,
  MovedFrom,
  MoveForm,
  Problem,
  RemarkForm,
  useCan,
  useFilters,
  useMe,
  visitorNames,
  VisitState,
  visitTime,
  ListState,
  SectionTitle,
} from "@gatepass/web-ui";

type Booking = Schemas["Booking"];
type Page = { items: Booking[]; next_cursor: string | null };

/** What an employee does about the people who visit them. */
export function Hosting() {
  const { session } = useSession();
  const can = useCan();
  const me = useMe();
  const filters = useFilters();
  const all = filters.get("show") === "all";
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-3xl">Your visitors</h1>
        {me.data?.employee_id && can("booking.create") && can("booking.approve.own") && (
          <Link href="/hosting/new" className={buttonLook()}>
            Invite a visitor
          </Link>
        )}
      </div>
      <Requests
        id="requests"
        title="Waiting for your answer"
        empty="No requests. We send you an email when somebody asks to visit you."
        load={(cursor) =>
          unwrap(session.api.GET("/employee/bookings/pending", { params: { query: { cursor } } }))
        }
      />
      {can("booking.approve.override") && can("booking.read") && (
        <Requests
          id="unanswerable"
          override
          title="Nobody else can answer these"
          note="The person to meet has no account or can't approve visits. Answer for them after you have asked them."
          load={(cursor) =>
            unwrap(
              session.api.GET("/reception/bookings", {
                params: { query: { needs_fallback: true, cursor } },
              }),
            )
          }
        />
      )}
      <section aria-labelledby="visits" className="mt-10">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <SectionTitle id="visits" icon={CalendarDays}>
            {all ? "All your visits" : "Coming up"}
          </SectionTitle>
          <Button look="quiet" onClick={() => filters.set("show", all ? "" : "all")}>
            {all ? "Show only what is coming up" : "Show past visits too"}
          </Button>
        </div>
        <List key={String(all)} all={all} />
      </section>
    </>
  );
}

function usePages(name: string, load: (cursor?: string) => Promise<Page>) {
  return useInfiniteQuery({
    queryKey: ["visits", name],
    queryFn: ({ pageParam }) => load(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    refetchInterval: 30_000,
  });
}

function ShowMore({ list }: { list: ReturnType<typeof usePages> }) {
  if (!list.hasNextPage) return null;
  return (
    <div className="mt-5">
      <Button look="quiet" busy={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
        Show more
      </Button>
    </div>
  );
}

/** Requests with the buttons to answer them. Without `empty`, no requests means no section. */
function Requests({
  id,
  title,
  note,
  empty,
  override = false,
  load,
}: {
  id: string;
  title: string;
  note?: string;
  empty?: string;
  override?: boolean;
  load: (cursor?: string) => Promise<Page>;
}) {
  const list = usePages(id, load);
  const [answering, setAnswering] = useState<{ visit: Booking; approve: boolean }>();
  const requests = list.data?.pages.flatMap((page) => page.items) ?? [];
  if (!empty && !answering && requests.length === 0 && !list.error) return null;
  return (
    <section aria-labelledby={id} className="mt-10">
      <SectionTitle id={id} icon={Handshake}>
        {title}
      </SectionTitle>
      {note && <p className="mt-1 max-w-prose text-muted">{note}</p>}
      <Problem error={list.error} />
      <ListState
        icon={Handshake}
        className="mt-3"
        loading={list.isPending && "Loading requests"}
        empty={list.isSuccess && requests.length === 0 && empty}
      />
      <ul className="mt-2 grid gap-4">
        {requests.map((visit) => (
          <li key={visit.id} className="panel">
            <h3 className="text-xl font-semibold">{visitorNames(visit)}</h3>
            {visit.organization && <p className="text-muted">{visit.organization}</p>}
            <dl className="mt-3 grid gap-x-6 gap-y-1 sm:grid-cols-[auto_1fr]">
              {override && <Fact name="Wants to meet">{visit.meeting_person.full_name}</Fact>}
              <Fact name="Time">
                {visitTime(visit.scheduled_start, visit.scheduled_end, visit.location.timezone)}
              </Fact>
              <Fact name="Location">{visit.location.name}</Fact>
              <Fact name="Purpose">{visit.purpose}</Fact>
              {visit.people.length > 1 && (
                <Fact name="People">{visit.people.map((p) => p.full_name).join(", ")}</Fact>
              )}
            </dl>
            <div className="mt-3 grid gap-3">
              <MovedFrom visit={visit} />
              <p className="text-sm text-muted">Expires if nobody answers by {answerBy(visit)}.</p>
              <div className="flex flex-wrap gap-3">
                <Button onClick={() => setAnswering({ visit, approve: true })}>
                  Approve<span className="sr-only"> the visit of {visitorNames(visit)}</span>
                </Button>
                <Button look="quiet" onClick={() => setAnswering({ visit, approve: false })}>
                  Decline<span className="sr-only"> the visit of {visitorNames(visit)}</span>
                </Button>
              </div>
            </div>
          </li>
        ))}
      </ul>
      <ShowMore list={list} />
      {answering && (
        <Answer {...answering} override={override} onClose={() => setAnswering(undefined)} />
      )}
    </section>
  );
}

function Answer({
  visit,
  approve,
  override,
  onClose,
}: {
  visit: Booking;
  approve: boolean;
  override: boolean;
  onClose: () => void;
}) {
  const { session } = useSession();
  const queries = useQueryClient();
  const send = async (comment: string | null) => {
    const params = { path: { id: visit.id } };
    const body = { request_id: visit.request!.id, comment };
    const { api } = session;
    if (override) {
      await unwrap(
        approve
          ? api.POST("/reception/bookings/{id}/approve", { params, body })
          : api.POST("/reception/bookings/{id}/reject", { params, body }),
      );
    } else {
      await unwrap(
        approve
          ? api.POST("/employee/bookings/{id}/approve", { params, body })
          : api.POST("/employee/bookings/{id}/reject", { params, body }),
      );
    }
    onClose();
    await queries.invalidateQueries({ queryKey: ["visits"] });
  };
  return (
    <Dialog
      title={`${approve ? "Approve" : "Decline"} the visit of ${visitorNames(visit)}?`}
      onClose={onClose}
    >
      <p className="mb-5">
        {visitTime(visit.scheduled_start, visit.scheduled_end, visit.location.timezone)},{" "}
        {visit.location.name}
      </p>
      <RemarkForm
        label={
          override
            ? `Why do you answer for ${visit.meeting_person.full_name}?`
            : approve
              ? "Message to the visitor (optional)"
              : "Reason"
        }
        hint={
          override
            ? "The visitor sees it, and it is kept in the audit log with your name."
            : approve
              ? "For example: ask for me at the front desk."
              : "The visitor sees it."
        }
        required={override || !approve}
        action={approve ? "Approve visit" : "Decline visit"}
        send={send}
      />
    </Dialog>
  );
}

function List({ all }: { all: boolean }) {
  const { session } = useSession();
  const list = usePages(all ? "all" : "upcoming", (cursor) => {
    const params = { query: { cursor } };
    return all
      ? unwrap(session.api.GET("/employee/bookings", { params }))
      : unwrap(session.api.GET("/employee/visitors/upcoming", { params }));
  });
  const [opened, setOpened] = useState<string>();
  const visits = list.data?.pages.flatMap((page) => page.items) ?? [];
  const visit = visits.find((v) => v.id === opened);
  return (
    <>
      <Problem error={list.error} />
      <ListState
        icon={Handshake}
        className="mt-3"
        loading={list.isPending && "Loading visits"}
        empty={
          list.isSuccess &&
          visits.length === 0 &&
          (all ? "Nobody has visited you yet." : "No approved visits ahead.")
        }
      />
      {visits.length > 0 && (
        <ul className="rows mt-2">
          {visits.map((v) => (
            <li
              key={v.id}
              className="relative flex flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3 hover:bg-accent-soft/60"
            >
              <div className="min-w-0 flex-1 basis-56">
                <button
                  type="button"
                  onClick={() => setOpened(v.id)}
                  className="text-left font-semibold underline-offset-4 after:absolute after:inset-0 hover:underline"
                >
                  {visitorNames(v)}
                </button>
                <p className="text-sm text-muted">
                  {visitTime(v.scheduled_start, v.scheduled_end, v.location.timezone)},{" "}
                  {v.location.name}
                </p>
              </div>
              <VisitState status={v.status} />
            </li>
          ))}
        </ul>
      )}
      <ShowMore list={list} />
      {visit && <Details visit={visit} onClose={() => setOpened(undefined)} />}
    </>
  );
}

function Details({ visit, onClose }: { visit: Booking; onClose: () => void }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const [step, setStep] = useState<"move" | "cancel">();
  const params = { path: { id: visit.id } };
  const changeable = visit.status === "approved" || visit.status === "pending_approval";
  const done = async () => {
    onClose();
    await queries.invalidateQueries({ queryKey: ["visits"] });
  };
  const names = visitorNames(visit);
  if (step === "move") {
    return (
      <Dialog title={`Move the visit of ${names}`} onClose={onClose}>
        <MoveForm
          visit={visit}
          note="The new time counts as approved by you, and the visitor gets a message."
          send={async (body) => {
            await unwrap(session.api.POST("/employee/bookings/{id}/reschedule", { params, body }));
            await done();
          }}
        />
      </Dialog>
    );
  }
  if (step === "cancel") {
    return (
      <Dialog title={`Cancel the visit of ${names}?`} onClose={onClose}>
        <RemarkForm
          label="Reason"
          hint="The visitor sees it."
          action="Cancel visit"
          required
          send={async (reason) => {
            const body = { reason: reason ?? "" };
            await unwrap(session.api.POST("/employee/bookings/{id}/cancel", { params, body }));
            await done();
          }}
        />
      </Dialog>
    );
  }
  return (
    <Dialog title={names} onClose={onClose}>
      <VisitState status={visit.status} />
      <dl className="mt-4 grid gap-x-6 gap-y-2 sm:grid-cols-[auto_1fr]">
        {visit.organization && <Fact name="Organization">{visit.organization}</Fact>}
        <Fact name="Time">
          {visitTime(visit.scheduled_start, visit.scheduled_end, visit.location.timezone)}
        </Fact>
        <Fact name="Location">{visit.location.name}</Fact>
        <Fact name="Purpose">{visit.purpose}</Fact>
        <Fact name="People">
          <ul>
            {visit.people.map((p) => (
              <li key={p.visitor_id}>
                {p.full_name}
                <span className="block text-sm text-muted">
                  {identityStates[p.identity_status]}
                </span>
              </li>
            ))}
          </ul>
        </Fact>
        {visit.decision?.comment && (
          <Fact name={`Message of ${visit.decision.decided_by}`}>{visit.decision.comment}</Fact>
        )}
      </dl>
      <div className="mt-6 flex flex-wrap gap-3">
        {changeable && (
          <>
            <Button look="quiet" onClick={() => setStep("move")}>
              Change time
            </Button>
            <Button look="quiet" onClick={() => setStep("cancel")}>
              Cancel visit
            </Button>
          </>
        )}
        <Button look="quiet" onClick={onClose}>
          Close
        </Button>
      </div>
    </Dialog>
  );
}

function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div className="sm:contents">
      <dt className="text-muted">{name}</dt>
      <dd>{children}</dd>
    </div>
  );
}
