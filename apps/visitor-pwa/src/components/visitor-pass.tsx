"use client";

import { Clock, UserRound, Download } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import type { Text, Words } from "@gatepass/language";
import { useWords } from "@gatepass/language/react";
import {
  buttonLook,
  momentAt,
  PassCard,
  Problem,
  QrCode,
  visitTime,
  PageLoading,
  Note,
} from "@gatepass/web-ui";

import { api } from "./api";
import { Fact, Facts, Place } from "./facts";
import { useFragment } from "./fragment";

type Pass = Schemas["PublicPass"];

/** The pass of one person, for whoever has its code. */
export function VisitorPass() {
  const token = useFragment();
  if (token === undefined) return null;
  if (!token) return <WrongLink />;
  return <Opened key={token} token={token} />;
}

function Opened({ token }: { token: string }) {
  const words = useWords();
  const { t } = words;
  const [opened, setOpened] = useState<Pass>();
  const [error, setError] = useState<Error | null>(null);
  const load = useCallback(async () => {
    try {
      const params = { path: { passToken: token } };
      setOpened(await unwrap(api.GET("/public/passes/{passToken}", { params })));
      setError(null);
    } catch (cause) {
      setError(cause as Error);
    }
  }, [token]);
  const missing = error instanceof ApiError && error.status === 404;
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- it sets state after the answer
    void load();
    // Reception may check the document, or withdraw the pass, while the page is open.
    const timer = setInterval(() => document.hidden || void load(), 30_000);
    return () => clearInterval(timer);
  }, [load]);
  const shown = Boolean(opened?.pass);
  useEffect(() => {
    if (shown) return stayAwake();
  }, [shown]);

  if (missing) return <WrongLink />;
  if (!opened) {
    return (
      <PassCard issuer="GatePass" title={t("Visitor pass")}>
        {error ? <Problem error={error} /> : <PageLoading>{t("Loading")}</PageLoading>}
      </PassCard>
    );
  }
  const { tenant, pass } = opened;
  if (!pass) {
    return (
      <PassCard
        issuer={tenant.name}
        strapColor={tenant.brand_color}
        title={t("This pass is no longer valid")}
      >
        <p role="status">{over(opened, words)}</p>
      </PassCard>
    );
  }
  const zone = pass.location.timezone;
  const alarming = opened.state === "identity_required" || opened.state === "identity_rejected";
  return (
    <PassCard issuer={tenant.name} strapColor={tenant.brand_color} title={pass.full_name}>
      {pass.organization && <p className="-mt-5 mb-5 text-lg">{pass.organization}</p>}
      {/* A code that was loaded once can still be scanned without a connection. */}
      <Problem error={error} />
      <Note role="status" tone={alarming ? "wait" : "good"}>
        {say(opened.state, momentAt(pass.valid_from, zone, words), words)}
      </Note>
      <QrCode
        text={window.location.origin + "/p#" + token}
        label={t("The code to show at the gate")}
        className="-mx-4 mt-3 w-[calc(100%+2rem)] max-w-none"
      />
      <p className="text-center text-2xl font-semibold tabular-nums">{pass.number}</p>
      <p className="mt-1 text-center text-sm text-muted">
        {t("If the code can’t be scanned, make your screen brighter or read out this number.")}
      </p>
      <Facts>
        <Fact name={t("Time")} icon={Clock}>
          {visitTime(pass.scheduled_start, pass.scheduled_end, zone, words)}
        </Fact>
        <Fact name={t("Person to meet")} icon={UserRound}>
          {pass.meeting_person}
        </Fact>
        <Place {...pass.location} />
      </Facts>
      <div className="mt-7 border-t border-line pt-6">
        <a
          href={`/api/v1/public/passes/${encodeURIComponent(token)}/pdf`}
          download
          className={buttonLook("quiet")}
        >
          <Download aria-hidden />
          {t("Save as PDF")}
        </a>
        <p className="mt-3 text-sm text-muted">
          {t(
            "This pass is for {name} only. Whoever has the code can use it, so don’t post it anywhere.",
            { name: pass.full_name },
          )}
        </p>
      </div>
    </PassCard>
  );
}

/** Keeps the screen on while the pass is open, where the browser can do that. */
function stayAwake() {
  let lock: WakeLockSentinel | undefined;
  let left = false;
  const ask = async () => {
    if (document.hidden || !("wakeLock" in navigator)) return;
    try {
      lock = await navigator.wakeLock.request("screen");
      if (left) await lock.release();
    } catch {
      // The battery is low, for example. The pass works without it.
    }
  };
  void ask();
  // The browser ends it when somebody looks at another page.
  document.addEventListener("visibilitychange", ask);
  return () => {
    left = true;
    document.removeEventListener("visibilitychange", ask);
    void lock?.release();
  };
}

function WrongLink() {
  const { t } = useWords();
  return (
    <PassCard issuer="GatePass" title={t("This pass does not exist")}>
      <p>{t("Open the whole link from the message that you got. It may have been cut off.")}</p>
    </PassCard>
  );
}

function say(state: Pass["state"], from: string, { t }: Words) {
  switch (state) {
    case "identity_required":
      return t(
        "Go to reception first. The gate opens after they have checked your identity document.",
      );
    case "identity_rejected":
      return t(
        "Reception could not accept your identity document. Go to reception when you arrive.",
      );
    case "too_early":
      return t("This pass works from {time}.", { time: from });
    case "used":
      return t("You have come in with this pass. Show the same code when you leave.");
    default:
      return t("This pass is valid now. Show the code at the gate.");
  }
}

const endings: Record<"replaced" | "moved" | "cancelled", Text> = {
  replaced: "A newer pass has replaced it. Open the link in the latest message.",
  moved: "The visit was moved to another time. You get a new pass when that time is approved.",
  cancelled: "The visit was cancelled.",
};

function over({ state, revoke_cause, tenant }: Pass, { t }: Words) {
  if (state === "expired") return t("Its time is over.");
  if (state === "left") {
    return t("You have left, so your visit is over. Thank you for coming.");
  }
  if (revoke_cause === "replaced" || revoke_cause === "moved" || revoke_cause === "cancelled") {
    return t(endings[revoke_cause]);
  }
  return t("It was withdrawn. Ask {organization} or the person you wanted to meet.", {
    organization: tenant.name,
  });
}
