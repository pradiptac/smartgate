"use client";

import { ClipboardList, Clock, IdCard, QrCode, UserRound, Users } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import type { Text, Words } from "@gatepass/language";
import { useWords } from "@gatepass/language/react";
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
  PageLoading,
  Note,
  SectionTitle,
} from "@gatepass/web-ui";

import { api } from "./api";
import { Facts, Fact, Place } from "./facts";
import { useFragment } from "./fragment";
import { Notice } from "./notice";

type Booking = Schemas["PublicBooking"];

/** Where a visit stands, for whoever has the link to it. */
export function FollowVisit({ tenant }: { tenant: string }) {
  const token = useFragment();
  if (token === undefined) return null;
  // Also the first moment after a booking, until the address has changed.
  if (!token) return <WrongLink />;
  return <Follow key={token} tenant={tenant} token={token} />;
}

function Follow({ tenant, token }: { tenant: string; token: string }) {
  const words = useWords();
  const { t } = words;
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
      <PassCard issuer="GatePass" title={t("Your visit")}>
        {error ? <Problem error={error} /> : <PageLoading>{t("Loading")}</PageLoading>}
      </PassCard>
    );
  }
  const path = { publicToken: token };
  const done = async () => {
    await load();
    setOpen(undefined);
  };
  const zone = booking.location.timezone;
  return (
    <PassCard
      issuer={booking.tenant.name}
      strapColor={booking.tenant.brand_color}
      title={t(titles[booking.status])}
    >
      <Problem error={error} />
      <p role="status">{explain(booking, words)}</p>
      {booking.comment && (
        <blockquote className="mt-4 rounded-r-lg border-l-4 border-strap bg-strap-soft/60 px-4 py-2">
          {booking.comment}
        </blockquote>
      )}
      <Passes passes={booking.passes} />
      <Facts>
        <Fact name={t("Time")} icon={Clock}>
          {visitTime(booking.scheduled_start, booking.scheduled_end, zone, words)}
        </Fact>
        <Fact name={t("Person to meet")} icon={UserRound}>
          {booking.meeting_person.full_name}
          {booking.meeting_person.designation && (
            <span className="block text-muted">{booking.meeting_person.designation}</span>
          )}
        </Fact>
        <Place {...booking.location} />
        <Fact name={t("Purpose")} icon={ClipboardList}>
          {booking.purpose}
        </Fact>
        {booking.people > 1 && (
          <Fact name={t("People")} icon={Users}>
            {booking.people}
          </Fact>
        )}
      </Facts>
      {booking.changeable && booking.identity.state !== "not_required" && (
        <Identity booking={booking} onSend={() => setOpen("document")} />
      )}
      {booking.changeable && (
        <div className="mt-7 flex flex-wrap gap-3 border-t border-line pt-6">
          <Button look="quiet" onClick={() => setOpen("move")}>
            {t("Change time")}
          </Button>
          <Button look="quiet" onClick={() => setOpen("cancel")}>
            {t("Cancel visit")}
          </Button>
        </div>
      )}
      {!booking.changeable && (
        <p className="mt-7">
          <Link href={`/${tenant}`} className={buttonLook("quiet")}>
            {t("Book another visit")}
          </Link>
        </p>
      )}
      {open === "move" && (
        <Dialog title={t("Change the time")} onClose={() => setOpen(undefined)}>
          <MoveForm
            visit={booking}
            note={t("{name} has to approve the new time.", {
              name: booking.meeting_person.full_name,
            })}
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
        <Dialog title={t("Cancel this visit?")} onClose={() => setOpen(undefined)}>
          <RemarkForm
            label={t("Reason (optional)")}
            hint={t("{organization} sees it.", { organization: booking.tenant.name })}
            action={t("Cancel visit")}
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
        <Dialog title={t("Send your identity document")} onClose={() => setOpen(undefined)}>
          <SendDocument booking={booking} token={token} onSent={done} />
        </Dialog>
      )}
    </PassCard>
  );
}

function WrongLink() {
  const { t } = useWords();
  return (
    <PassCard issuer="GatePass" title={t("This link does not work")}>
      <p>{t("Open the whole link from the message that you got. It may have been cut off.")}</p>
    </PassCard>
  );
}

const titles: Record<Booking["status"], Text> = {
  pending_approval: "Request sent",
  approved: "Your visit is approved",
  rejected: "Your visit was declined",
  cancelled: "This visit is cancelled",
  expired: "Nobody answered in time",
  no_show: "This visit is over",
  completed: "This visit is over",
};

function explain(b: Booking, words: Words) {
  const { t } = words;
  const host = b.meeting_person.full_name;
  switch (b.status) {
    case "pending_approval":
      return t(
        "{name} has until {time} to answer. We will send you a message. Keep this page to follow your request.",
        { name: host, time: momentAt(b.answer_by!, b.location.timezone, words) },
      );
    case "approved":
      return t(
        b.identity.state === "missing" || b.identity.state === "rejected"
          ? "Send your identity document before you come, so that you don't have to wait at reception."
          : "Show your pass when you arrive.",
      );
    case "rejected":
      return t("{name} can't receive you at this time.", { name: host });
    case "expired":
      return t("Your request to {name} has expired. You can book another time.", { name: host });
    case "cancelled":
      return t("Nobody expects you any more.");
    default:
      return t("You can book another visit at any time.");
  }
}

function Passes({ passes }: { passes: Booking["passes"] }) {
  const { t } = useWords();
  const [only, another] = passes;
  if (!only) return null;
  // Not a Link: the page of a pass reads its key from the address when it loads.
  if (!another) {
    return (
      <p className="mt-5 grid">
        <a href={`/p#${only.token}`} className={buttonLook()}>
          <QrCode aria-hidden />
          {t("Open your pass")}
        </a>
      </p>
    );
  }
  return (
    <section aria-labelledby="passes" className="mt-6">
      <SectionTitle id="passes" icon={IdCard}>
        {t("Passes")}
      </SectionTitle>
      <p className="text-muted">{t("Each person needs their own. Open it and send it to them.")}</p>
      <ul className="rows mt-3">
        {passes.map((pass) => (
          <li key={pass.token}>
            <a
              href={`/p#${pass.token}`}
              className="flex min-h-12 items-center gap-3 px-4 py-2 font-semibold text-accent -outline-offset-3 hover:bg-accent-soft"
            >
              <QrCode aria-hidden className="size-5 shrink-0" />
              {t("Pass for {name}", { name: pass.full_name })}
            </a>
          </li>
        ))}
      </ul>
    </section>
  );
}

function Identity({ booking, onSend }: { booking: Booking; onSend: () => void }) {
  const { t } = useWords();
  const { state, reason } = booking.identity;
  const says: Record<Exclude<typeof state, "not_required" | "rejected">, Text> = {
    missing: "Reception needs to see an identity document.",
    checking: "Your file has arrived. We are checking it for malware.",
    waiting: "Your document has arrived. Reception will check it.",
    refused: "The file was damaged or unsafe, so it was deleted. Send another one.",
    verified: "Reception has checked your document.",
  };
  const rejected = reason
    ? t("Reception could not accept your document: {reason}", { reason })
    : t("Reception could not accept your document.");
  if (state === "not_required") return null;
  const needed = state === "missing" || state === "refused" || state === "rejected";
  return (
    <section aria-labelledby="identity" className="mt-6">
      <Note tone={needed ? "bad" : "good"}>
        <h2 id="identity" className="text-base">
          {t("Identity document")}
        </h2>
        <p role="status">{state === "rejected" ? rejected : t(says[state])}</p>
        {needed && (
          <div className="mt-3">
            <Button onClick={onSend}>{t("Send document")}</Button>
          </div>
        )}
      </Note>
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
  const [problem, setProblem] = useState<Text>();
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
