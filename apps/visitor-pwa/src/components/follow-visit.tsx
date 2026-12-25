"use client";

import Link from "next/link";
import { useCallback, useEffect, useState, useSyncExternalStore, type ReactNode } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import {
  Button,
  buttonLook,
  Dialog,
  momentAt,
  MoveForm,
  PassCard,
  Problem,
  RemarkForm,
  sendFile,
  UploadForm,
  visitTime,
} from "@gatepass/web-ui";

import { api } from "./api";
import { Notice } from "./notice";

type Booking = Schemas["PublicBooking"];

const onHashChange = (listen: () => void) => {
  window.addEventListener("hashchange", listen);
  return () => window.removeEventListener("hashchange", listen);
};

/** Where a visit stands, for whoever has the link to it. */
export function FollowVisit({ tenant }: { tenant: string }) {
  const token = useSyncExternalStore(
    onHashChange,
    () => window.location.hash.slice(1),
    () => undefined,
  );
  if (token === undefined) return null;
  // Also the first moment after a booking, until the address has changed.
  if (!token) return <WrongLink />;
  return <Follow key={token} tenant={tenant} token={token} />;
}

function Follow({ tenant, token }: { tenant: string; token: string }) {
  const [booking, setBooking] = useState<Booking>();
  const [error, setError] = useState<Error | null>(null);
  const [open, setOpen] = useState<"move" | "cancel" | "document">();
  const load = useCallback(async () => {
    try {
      const params = { path: { publicToken: token } };
      setBooking(await unwrap(api.GET("/public/bookings/{publicToken}", { params })));
      setError(null);
    } catch (cause) {
      setError(cause as Error);
    }
  }, [token]);
  // The answer and the check of a file can come at any moment.
  const pause = booking?.identity.state === "checking" ? 2_000 : 30_000;
  const settled = booking ? !booking.changeable : false;
  const missing = error instanceof ApiError && error.status === 404;
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- it sets state after the answer
    void load();
  }, [load]);
  useEffect(() => {
    if (settled || missing) return;
    const timer = setInterval(() => document.hidden || void load(), pause);
    return () => clearInterval(timer);
  }, [load, pause, settled, missing]);

  if (missing) return <WrongLink />;
  if (!booking) {
    return (
      <PassCard issuer="GatePass" title="Your visit">
        {error ? <Problem error={error} /> : <p role="status">Loading</p>}
      </PassCard>
    );
  }
  const path = { publicToken: token };
  const done = async () => {
    await load();
    setOpen(undefined);
  };
  const zone = booking.location.timezone;
  const { address } = booking.location;
  const lines = address
    ? [
        address.line1,
        address.line2,
        [address.city, address.postal_code].filter(Boolean).join(" "),
        address.state,
      ].filter(Boolean)
    : [];
  return (
    <PassCard
      issuer={booking.tenant.name}
      strapColor={booking.tenant.brand_color}
      title={titles[booking.status]}
    >
      <Problem error={error} />
      <p role="status">{explain(booking)}</p>
      {booking.comment && (
        <blockquote className="mt-4 border-l-4 border-strap pl-3">{booking.comment}</blockquote>
      )}
      <dl className="mt-6 grid gap-4">
        <Fact name="Time">{visitTime(booking.scheduled_start, booking.scheduled_end, zone)}</Fact>
        <Fact name="Person to meet">
          {booking.meeting_person.full_name}
          {booking.meeting_person.designation && (
            <span className="block text-muted">{booking.meeting_person.designation}</span>
          )}
        </Fact>
        <Fact name="Place">
          {booking.location.name}
          {lines.map((line) => (
            <span key={line} className="block text-muted">
              {line}
            </span>
          ))}
        </Fact>
        <Fact name="Purpose">{booking.purpose}</Fact>
        {booking.people > 1 && <Fact name="People">{booking.people}</Fact>}
      </dl>
      {booking.changeable && booking.identity.state !== "not_required" && (
        <Identity booking={booking} onSend={() => setOpen("document")} />
      )}
      {booking.changeable && (
        <div className="mt-7 flex flex-wrap gap-3 border-t border-line pt-6">
          <Button look="quiet" onClick={() => setOpen("move")}>
            Change time
          </Button>
          <Button look="quiet" onClick={() => setOpen("cancel")}>
            Cancel visit
          </Button>
        </div>
      )}
      {!booking.changeable && (
        <p className="mt-7">
          <Link href={`/${tenant}`} className={buttonLook("quiet")}>
            Book another visit
          </Link>
        </p>
      )}
      {open === "move" && (
        <Dialog title="Change the time" onClose={() => setOpen(undefined)}>
          <MoveForm
            visit={booking}
            note={`${booking.meeting_person.full_name} has to approve the new time.`}
            send={async (body) => {
              await unwrap(
                api.POST("/public/bookings/{publicToken}/reschedule", { params: { path }, body }),
              );
              await done();
            }}
          />
        </Dialog>
      )}
      {open === "cancel" && (
        <Dialog title="Cancel this visit?" onClose={() => setOpen(undefined)}>
          <RemarkForm
            label="Reason (optional)"
            hint={`${booking.tenant.name} sees it.`}
            action="Cancel visit"
            send={async (reason) => {
              await unwrap(
                api.POST("/public/bookings/{publicToken}/cancel", {
                  params: { path },
                  body: { reason },
                }),
              );
              await done();
            }}
          />
        </Dialog>
      )}
      {open === "document" && (
        <Dialog title="Send your identity document" onClose={() => setOpen(undefined)}>
          <SendDocument booking={booking} token={token} onSent={done} />
        </Dialog>
      )}
    </PassCard>
  );
}

const WrongLink = () => (
  <PassCard issuer="GatePass" title="This link does not work">
    <p>Open the whole link from the message that you got. It may have been cut off.</p>
  </PassCard>
);

const titles: Record<Booking["status"], string> = {
  pending_approval: "Request sent",
  approved: "Your visit is approved",
  rejected: "Your visit was declined",
  cancelled: "This visit is cancelled",
  expired: "Nobody answered in time",
  no_show: "This visit is over",
  completed: "This visit is over",
};

function explain(b: Booking) {
  const host = b.meeting_person.full_name;
  switch (b.status) {
    case "pending_approval":
      return `${host} has until ${momentAt(b.answer_by!, b.location.timezone)} to answer. We will send you a message. Keep this page to follow your request.`;
    case "approved":
      return b.identity.state === "missing" || b.identity.state === "rejected"
        ? "Send your identity document before you come, so that you don't have to wait at reception."
        : "Show this page at reception when you arrive.";
    case "rejected":
      return `${host} can't receive you at this time.`;
    case "expired":
      return `Your request to ${host} has expired. You can book another time.`;
    case "cancelled":
      return "Nobody expects you any more.";
    default:
      return "You can book another visit at any time.";
  }
}

function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-sm text-muted">{name}</dt>
      <dd>{children}</dd>
    </div>
  );
}

function Identity({ booking, onSend }: { booking: Booking; onSend: () => void }) {
  const { state, reason } = booking.identity;
  const words = {
    not_required: "",
    missing: "Reception needs to see an identity document.",
    checking: "Your file has arrived. We are checking it for malware.",
    waiting: "Your document has arrived. Reception will check it.",
    refused: "The file was damaged or unsafe, so it was deleted. Send another one.",
    verified: "Reception has checked your document.",
    rejected: `Reception could not accept your document${reason ? `: ${reason}` : "."}`,
  }[state];
  const needed = state === "missing" || state === "refused" || state === "rejected";
  return (
    <section
      aria-labelledby="identity"
      className={`mt-6 rounded-lg border-l-4 px-4 py-3 ${needed ? "border-danger bg-danger-soft" : "border-green bg-green-soft"}`}
    >
      <h2 id="identity" className="text-base">
        Identity document
      </h2>
      <p role="status">{words}</p>
      {needed && (
        <div className="mt-3">
          <Button onClick={onSend}>Send document</Button>
        </div>
      )}
    </section>
  );
}

function SendDocument({
  booking,
  token,
  onSent,
}: {
  booking: Booking;
  token: string;
  onSent: () => Promise<void>;
}) {
  const [problem, setProblem] = useState<string>();
  const path = { publicToken: token };
  const notice = booking.privacy_notice;
  return (
    <UploadForm
      send={async ({ announce, file }, onProgress, form) => {
        const refused = notice && form.get("accept") !== "on";
        setProblem(refused ? "Accept the notice to send your document." : undefined);
        if (refused) return;
        const started = await unwrap(
          api.POST("/public/bookings/{publicToken}/documents", {
            params: { path },
            body: { ...announce, privacy_notice_version: notice?.version ?? null },
          }),
        );
        await sendFile(started.upload, file, onProgress);
        await unwrap(
          api.POST("/public/bookings/{publicToken}/documents/{id}/complete", {
            params: { path: { ...path, id: started.id } },
          }),
        );
        await onSent();
      }}
    >
      {notice && <Notice name={booking.tenant.name} text={notice.text} problem={problem} />}
    </UploadForm>
  );
}
