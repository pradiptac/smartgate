"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { History, Users } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  answerBy,
  Button,
  Dialog,
  identityStates,
  momentAt,
  MovedFrom,
  MoveForm,
  Problem,
  RemarkForm,
  stepName,
  useCan,
  visitorNames,
  VisitState,
  visitTime,
  PageLoading,
  BackLink,
  Fact,
  Facts,
  Timeline,
  TimelineStep,
  SectionTitle,
} from "../index";

import { VisitPasses } from "./visit-passes";

type Detail = Schemas["BookingDetail"];

const sources: Record<Detail["source"], string> = {
  online: "Booked online",
  invitation: "Invited by the person to meet",
  reception: "Booked by reception",
  walk_in: "Came without a booking",
};

/** One visit: who, whom, when, what was decided and what happened to it. */
export function Visit({ id }: { id: string }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const can = useCan();
  const [open, setOpen] = useState<"move" | "cancel" | "approve" | "reject">();
  const params = { path: { id } };
  const query = useQuery({
    queryKey: ["visits", id],
    queryFn: () => unwrap(session.api.GET("/reception/bookings/{id}", { params })),
    refetchInterval: 20_000,
  });
  const visit = query.data;
  const close = () => setOpen(undefined);
  const done = async () => {
    await queries.invalidateQueries({ queryKey: ["visits"] });
    close();
  };
  const zone = visit?.location.timezone ?? "UTC";
  const host = visit?.meeting_person.full_name;
  // Once somebody has come, the visit runs its course.
  const started = visit?.people.some((person) => person.checked_in_at);
  const changeable =
    !started && (visit?.status === "pending_approval" || visit?.status === "approved");
  const answer = (action: "approve" | "reject") => async (comment: string | null) => {
    const body = { request_id: visit!.request!.id, comment };
    await unwrap(
      action === "approve"
        ? session.api.POST("/reception/bookings/{id}/approve", { params, body })
        : session.api.POST("/reception/bookings/{id}/reject", { params, body }),
    );
    await done();
  };
  return (
    <>
      <BackLink href="/visits">All visits</BackLink>
      <Problem error={query.error} />
      {query.isPending && <PageLoading />}
      {visit && (
        <>
          <h1 className="mt-2 text-3xl break-words">{visitorNames(visit)}</h1>
          <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-2">
            <VisitState status={visit.status} />
            <p className="text-lg">{visitTime(visit.scheduled_start, visit.scheduled_end, zone)}</p>
          </div>
          <div className="mt-5 grid max-w-2xl gap-3">
            <MovedFrom visit={visit} />
            {visit.request && (
              <p>
                {visit.needs_fallback
                  ? `${host} can't answer at the moment. An administrator has to answer instead, by `
                  : `${host} has to answer by `}
                {answerBy(visit)}.
              </p>
            )}
          </div>
          <div className="mt-6 grid items-start gap-x-8 gap-y-10 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
            <div>
              <Facts className="panel">
                <Fact name="Person to meet">
                  {host}
                  {visit.meeting_person.department && `, ${visit.meeting_person.department}`}
                </Fact>
                <Fact name="Location">{visit.location.name}</Fact>
                <Fact name="Purpose">{visit.purpose}</Fact>
                {visit.category && <Fact name="Type of visit">{visit.category}</Fact>}
                {visit.organization && <Fact name="Organization">{visit.organization}</Fact>}
                <Fact name="Origin">{sources[visit.source]}</Fact>
              </Facts>
              {changeable && (
                <div className="mt-5 flex flex-wrap gap-3">
                  {visit.request && can("booking.approve.override") && (
                    <>
                      <Button onClick={() => setOpen("approve")}>Approve for {host}</Button>
                      <Button look="quiet" onClick={() => setOpen("reject")}>
                        Decline for {host}
                      </Button>
                    </>
                  )}
                  {can("booking.update") && (
                    <Button look="quiet" onClick={() => setOpen("move")}>
                      Change time
                    </Button>
                  )}
                  {can("booking.cancel") && (
                    <Button look="quiet" onClick={() => setOpen("cancel")}>
                      Cancel visit
                    </Button>
                  )}
                </div>
              )}
              <section aria-labelledby="people" className="mt-10">
                <SectionTitle id="people" icon={Users}>
                  People
                </SectionTitle>
                <ul className="rows mt-3">
                  {visit.people.map((person) => (
                    <li
                      key={person.visitor_id}
                      className="relative flex flex-wrap items-center justify-between gap-x-6 gap-y-1 px-4 py-3 hover:bg-accent-soft/60"
                    >
                      <Link
                        href={`/visitors/${person.visitor_id}`}
                        className="font-semibold underline-offset-4 after:absolute after:inset-0 hover:underline"
                      >
                        {person.full_name}
                      </Link>
                      <p
                        className={
                          { rejected: "text-danger", verified: "text-green", pending: "" }[
                            person.identity_status as string
                          ] ?? "text-muted"
                        }
                      >
                        {identityStates[person.identity_status]}
                      </p>
                      {person.checked_in_at && (
                        <p className="basis-full text-sm text-muted">
                          Came in {momentAt(person.checked_in_at, zone)}
                          {person.checked_out_at
                            ? `, left ${momentAt(person.checked_out_at, zone)}`
                            : ", still inside"}
                        </p>
                      )}
                    </li>
                  ))}
                </ul>
              </section>
              {can("pass.read") && <VisitPasses id={id} zone={zone} />}
            </div>
            <section aria-labelledby="history" className="panel">
              <SectionTitle id="history" icon={History}>
                What happened
              </SectionTitle>
              <div className="mt-4">
                <Timeline>
                  {visit.history.map((step, i) => (
                    <TimelineStep
                      key={i}
                      time={momentAt(step.created_at, zone)}
                      title={
                        <>
                          <span className="font-semibold">{stepName(step)}</span>
                          {step.changed_by && ` by ${step.changed_by}`}
                        </>
                      }
                    >
                      {step.reason && <p className="break-words">{step.reason}</p>}
                    </TimelineStep>
                  ))}
                </Timeline>
              </div>
            </section>
          </div>
          {open === "move" && (
            <Dialog title="Change the time" onClose={close}>
              <MoveForm
                visit={visit}
                note={`${host} has to approve the new time.`}
                send={async (body) => {
                  await unwrap(
                    session.api.POST("/reception/bookings/{id}/reschedule", { params, body }),
                  );
                  await done();
                }}
              />
            </Dialog>
          )}
          {open === "cancel" && (
            <Dialog title="Cancel this visit?" onClose={close}>
              <RemarkForm
                label="Reason"
                hint="The visitor sees it."
                action="Cancel visit"
                required
                send={async (reason) => {
                  await unwrap(
                    session.api.POST("/reception/bookings/{id}/cancel", {
                      params,
                      body: { reason: reason ?? "" },
                    }),
                  );
                  await done();
                }}
              />
            </Dialog>
          )}
          {(open === "approve" || open === "reject") && visit.request && (
            <Dialog
              title={open === "approve" ? `Approve for ${host}?` : `Decline for ${host}?`}
              onClose={close}
            >
              <RemarkForm
                label={`Why do you answer for ${host}?`}
                hint="The visitor sees it, and it is kept in the audit log with your name."
                action={open === "approve" ? "Approve visit" : "Decline visit"}
                required
                send={answer(open)}
              />
            </Dialog>
          )}
        </>
      )}
    </>
  );
}
