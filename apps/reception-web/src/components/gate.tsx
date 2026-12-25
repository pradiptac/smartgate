"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRef, useState, useSyncExternalStore, type ReactNode } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Dialog,
  Field,
  momentAt,
  Problem,
  Select,
  TextArea,
  timeAt,
  useAction,
  useCan,
  useForm,
  visitTime,
} from "@gatepass/web-ui";

import { CodeCamera } from "./camera";
import { GateNotReady } from "./gate-setup";
import { Face, refreshInside } from "./inside";
import { allows, gateName, useStations, type Station } from "./stations";

type Direction = Schemas["Direction"];
type Preview = Schemas["ScanPreview"];

/** What was shown to the operator, with what it takes to act on it. */
interface Shown {
  preview: Preview;
  direction: Direction;
  /** Repeats of one confirmation carry one key, so that they count once. */
  key: string;
  token?: string;
  /** Without a scan. */
  exception?: { pass_number: string; reason: string };
}

/** What this browser remembers about the desk it stands on. */
const remembered = (name: string) => {
  const key = `gatepass.gate.${name}`;
  const listeners = new Set<() => void>();
  return {
    set(value: string) {
      localStorage.setItem(key, value);
      listeners.forEach((listener) => listener());
    },
    use: () =>
      useSyncExternalStore(
        (listener) => {
          listeners.add(listener);
          return () => listeners.delete(listener);
        },
        () => localStorage.getItem(key) ?? "",
        () => "",
      ),
  };
};
const lastGate = remembered("id");
const camera = remembered("camera");

export function GateDesk() {
  const stations = useStations({ poll: true });
  const wanted = lastGate.use();
  const open = stations.data?.items.filter((gate) => gate.allowed) ?? [];
  const gate = open.find(({ id }) => id === wanted) ?? open[0];
  return (
    <>
      <GateHeading />
      {stations.isPending && <p className="mt-6 text-muted">Loading</p>}
      {!stations.data && (
        <div className="mt-6">
          <Problem error={stations.error} />
        </div>
      )}
      {stations.data && !gate && <GateNotReady stations={stations.data} />}
      {gate && (
        <Scanner
          // Another gate starts anew: nothing scanned at the old one stays on screen.
          key={gate.id}
          gate={gate}
          chooser={
            open.length > 1 && (
              <div className="w-64">
                <Select
                  label="Gate"
                  value={gate.id}
                  onChange={(event) => lastGate.set(event.target.value)}
                >
                  {open.map((one) => (
                    <option key={one.id} value={one.id}>
                      {gateName(one, open)}
                    </option>
                  ))}
                </Select>
              </div>
            )
          }
        />
      )}
    </>
  );
}

export function GateHeading({ title = "Gate" }: { title?: string }) {
  const can = useCan();
  const links = [
    title !== "Gate" && can("gate.scan") && { href: "/gate", label: "Scan passes" },
    title !== "Gate activity" &&
      can("gate.event.read") && { href: "/gate/activity", label: "Activity" },
    title !== "Gate devices" && can("device.manage") && { href: "/gate/devices", label: "Devices" },
    can("emergency.read") && { href: "/emergency", label: "Emergency register" },
  ].filter((link) => link !== false);
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
      <h1 className="text-4xl">{title}</h1>
      <ul className="flex flex-wrap gap-x-6">
        {links.map(({ href, label }) => (
          <li key={href}>
            <Link href={href} className="inline-flex min-h-11 items-center text-green underline">
              {label}
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}

const directions: Record<Direction, string> = { entry: "Coming in", exit: "Going out" };

function Scanner({ gate, chooser }: { gate: Station; chooser: ReactNode }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const can = useCan();
  const reader = useRef<HTMLInputElement>(null);
  const [direction, setDirection] = useState<Direction>(allows(gate, "entry") ? "entry" : "exit");
  const [shown, setShown] = useState<Shown>();
  const [done, setDone] = useState<Schemas["Passage"]>();
  const [byHand, setByHand] = useState(false);
  const withCamera = camera.use() === "on";
  const inside = useQuery({
    queryKey: ["inside", { gate: gate.id }],
    queryFn: () =>
      unwrap(
        session.api.GET("/gate/current-inside", {
          params: { query: { location_id: gate.location_id } },
        }),
      ),
    refetchInterval: 20_000,
  });

  const confirm = useAction(async () => {
    const { direction: way, key, token, exception } = shown!;
    const params = { header: { "Idempotency-Key": key } };
    const body = { gate_id: gate.id, qr_token: token ?? "" };
    const passage = await unwrap(
      exception
        ? session.api.POST("/gate/manual-exception", {
            params,
            body: { gate_id: gate.id, direction: way, ...exception },
          })
        : way === "entry"
          ? session.api.POST("/gate/entry/authorize", { params, body })
          : session.api.POST("/gate/exit/authorize", { params, body }),
    );
    setShown(undefined);
    setDone(passage);
    reader.current?.focus({ preventScroll: true });
    await refreshInside(queries);
  });

  // The reader keeps the focus all the time. A code reader types the code and then Enter, so
  // with the focus on a button a second scan would press it, and nobody would have looked.
  const next = () => {
    setShown(undefined);
    setDone(undefined);
    confirm.reset();
    reader.current?.focus({ preventScroll: true });
  };
  const look = async (
    way: Direction,
    what: { token: string } | { exception: NonNullable<Shown["exception"]> },
  ) => {
    setShown(undefined);
    setDone(undefined);
    confirm.reset();
    const preview = await unwrap(
      session.api.POST("/gate/scan/validate", {
        body: {
          gate_id: gate.id,
          direction: way,
          ...("token" in what
            ? { qr_token: what.token }
            : { pass_number: what.exception.pass_number }),
        },
      }),
    );
    setShown({ preview, direction: way, key: crypto.randomUUID(), ...what });
  };
  const scan = useAction(async (text: string) => {
    if (reader.current) reader.current.value = "";
    if (text.trim()) await look(direction, { token: text.trim() });
  });
  const turn = useAction(async (way: Direction) => {
    setDirection(way);
    if (shown?.token) await look(way, { token: shown.token });
    reader.current?.focus({ preventScroll: true });
  });
  const mayWithoutScan = can(
    direction === "entry" ? "gate.exception.authorize" : "visitor.manual_checkout",
  );
  const busy = scan.busy || turn.busy;
  return (
    <>
      <div className="mt-6 flex flex-wrap items-end gap-x-8 gap-y-4">
        {chooser || <p className="py-3 text-lg">{gate.name}</p>}
        <fieldset>
          <legend className="sr-only">Direction</legend>
          <div className="flex rounded-lg border border-muted bg-card p-1">
            {(["entry", "exit"] as const)
              .filter((way) => allows(gate, way))
              .map((way) => (
                <label
                  key={way}
                  className="flex min-h-11 cursor-pointer items-center rounded-md px-5 text-lg font-semibold has-checked:bg-ink has-checked:text-card has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-green"
                >
                  <input
                    type="radio"
                    name="direction"
                    className="sr-only"
                    checked={direction === way}
                    onChange={() => {
                      setDirection(way);
                      next();
                    }}
                  />
                  {directions[way]}
                </label>
              ))}
          </div>
        </fieldset>
        <p className="py-2.5 text-muted lg:ml-auto">
          {inside.data &&
            (inside.data.items.length === 0
              ? "No visitor is inside"
              : inside.data.items.length === 1
                ? "1 visitor is inside"
                : `${inside.data.items.length} visitors are inside`)}
        </p>
      </div>

      <div className="mt-6 grid items-start gap-6 md:grid-cols-[1fr_1.4fr]">
        <div className="grid gap-4">
          {withCamera && (
            // On a phone the picture makes way for the decision.
            <div className={shown || done ? "max-md:hidden" : ""}>
              <CodeCamera
                paused={busy || Boolean(shown || done)}
                onRead={(text) => void scan.run(text)}
              />
            </div>
          )}
          <form
            autoComplete="off"
            onSubmit={(event) => {
              event.preventDefault();
              void scan.run(reader.current!.value);
            }}
          >
            <label htmlFor="reader" className="font-semibold">
              Code reader
            </label>
            <p id="reader-hint" className="text-sm text-muted">
              Scan the code on the phone, the paper or the card.
            </p>
            <input
              ref={reader}
              id="reader"
              aria-describedby="reader-hint"
              autoFocus
              // With the camera on, a keyboard on the screen would only cover the result.
              inputMode={withCamera ? "none" : undefined}
              autoComplete="off"
              autoCapitalize="off"
              spellCheck={false}
              className="mt-1.5 block min-h-11 w-full rounded-lg border border-muted bg-card px-3 text-base"
            />
          </form>
          <div className="flex flex-wrap gap-3">
            <Button
              look="quiet"
              onClick={() => {
                camera.set(withCamera ? "" : "on");
                reader.current?.focus({ preventScroll: true });
              }}
            >
              {withCamera ? "Turn off camera" : "Use camera"}
            </Button>
            {mayWithoutScan && (
              <Button look="quiet" onClick={() => setByHand(true)}>
                No code to scan
              </Button>
            )}
          </div>
        </div>

        <div aria-live="assertive">
          <Problem error={scan.error ?? turn.error} />
          {busy && <Waiting>Checking the pass</Waiting>}
          {!busy && !shown && !done && !scan.error && !turn.error && (
            <Waiting>
              {direction === "entry"
                ? "Ready for the next person who comes in."
                : "Ready for the next person who goes out."}
            </Waiting>
          )}
          {done && <Done passage={done} zone={gate.timezone} onNext={next} />}
          {shown && (
            <Result
              shown={shown}
              error={confirm.error}
              busy={confirm.busy}
              onConfirm={() => void confirm.run()}
              onNext={next}
              turn={
                // The same code opens the way in and the way out, so a wrong setting is easy to fix.
                shown.token && turnTo(shown, gate) ? (
                  <Button onClick={() => void turn.run(turnTo(shown, gate)!)}>
                    {turnTo(shown, gate) === "exit" ? "They are going out" : "They are coming in"}
                  </Button>
                ) : undefined
              }
            />
          )}
        </div>
      </div>
      {byHand && (
        <Dialog
          title={direction === "entry" ? "Let in without a scan" : "Let out without a scan"}
          onClose={() => setByHand(false)}
        >
          <WithoutScan
            onLook={async (exception) => {
              await look(direction, { exception });
              setByHand(false);
            }}
          />
        </Dialog>
      )}
    </>
  );
}

function turnTo({ preview, direction }: Shown, gate: Station): Direction | undefined {
  if (preview.reason_code === "PASS_ALREADY_USED" && allows(gate, "exit")) return "exit";
  if (preview.reason_code === "NOT_INSIDE" && direction === "exit" && allows(gate, "entry")) {
    return "entry";
  }
}

const Waiting = ({ children }: { children: ReactNode }) => (
  <p className="grid min-h-64 place-content-center rounded-2xl border-2 border-dashed border-line p-6 text-center text-lg text-muted">
    {children}
  </p>
);

const refusals: Record<Exclude<Schemas["ScanReason"], "PASS_VALID">, string> = {
  PASS_UNKNOWN: "Unknown code",
  PASS_REVOKED: "Pass withdrawn",
  PASS_EXPIRED: "Visit is over",
  PASS_TOO_EARLY: "Too early",
  PASS_ALREADY_USED: "Already used",
  BOOKING_CLOSED: "Visit called off",
  IDENTITY_REQUIRED: "Identity not checked",
  IDENTITY_REJECTED: "Document rejected",
  WRONG_LOCATION: "Wrong location",
  VISITOR_RESTRICTED: "Not allowed in",
  NOT_INSIDE: "Not inside",
  ALREADY_CHECKED_OUT: "Already left",
};

/** On a phone the result is below the reader, which keeps the focus. */
const bringIntoView = (result: HTMLElement | null) => result?.scrollIntoView({ block: "nearest" });

function Result({
  shown: { preview, direction, exception },
  error,
  busy,
  onConfirm,
  onNext,
  turn,
}: {
  shown: Shown;
  error: Error | null;
  busy: boolean;
  onConfirm: () => void;
  onNext: () => void;
  turn?: ReactNode;
}) {
  const { visitor, reason_code: code } = preview;
  const zone = preview.timezone ?? "UTC";
  const refused = code !== "PASS_VALID";
  return (
    <section
      ref={bringIntoView}
      aria-label="Result of the scan"
      className={`overflow-hidden rounded-2xl border-2 bg-card ${refused ? "border-danger" : "border-green"}`}
    >
      <div className={`px-6 py-4 text-card ${refused ? "bg-danger" : "bg-green"}`}>
        <h2 className="text-3xl">
          {refused ? refusals[code] : direction === "entry" ? "Pass is valid" : "May leave"}
        </h2>
        <p className="mt-1">
          {preview.message ??
            (direction === "entry"
              ? "Compare the person with the photo before you let them in."
              : "Compare the person with the photo.")}
          {code === "PASS_TOO_EARLY" &&
            visitor &&
            ` It starts to work ${momentAt(visitor.valid_from, zone)}.`}
          {code === "WRONG_LOCATION" && ` It is for ${preview.location_name}.`}
        </p>
      </div>
      <div className="grid gap-5 p-6">
        <Problem error={error} />
        {visitor?.watch && (
          <p className="rounded-lg border-l-4 border-strap bg-strap/20 px-4 py-3 font-semibold">
            Call your supervisor before you decide about this person.
          </p>
        )}
        {visitor && (
          <div className="flex flex-wrap gap-6">
            <Face key={visitor.pass_number} person={visitor} className="size-40 text-4xl" />
            <div className="min-w-0 flex-1 basis-60">
              <p className="text-2xl font-semibold break-words">{visitor.full_name}</p>
              <p>{[visitor.organization, visitor.category].filter(Boolean).join(", ")}</p>
              {!visitor.photo_url && <p className="mt-1 font-semibold">There is no photo.</p>}
              <dl className="mt-3 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
                <dt className="text-muted">Visits</dt>
                <dd>{[visitor.meeting_person, visitor.department].filter(Boolean).join(", ")}</dd>
                <dt className="text-muted">Purpose</dt>
                <dd>{visitor.purpose}</dd>
                <dt className="text-muted">Time</dt>
                <dd>{visitTime(visitor.scheduled_start, visitor.scheduled_end, zone)}</dd>
                {visitor.checked_in_at && (
                  <>
                    <dt className="text-muted">Came in</dt>
                    <dd>{momentAt(visitor.checked_in_at, zone)}</dd>
                  </>
                )}
                <dt className="text-muted">Pass</dt>
                <dd className="tabular-nums">{visitor.pass_number}</dd>
              </dl>
            </div>
          </div>
        )}
        {exception && (
          <p>
            Without a scan: <strong>{exception.reason}</strong>
          </p>
        )}
        <div className="flex flex-wrap gap-3">
          {!refused && (
            <Button busy={busy} onClick={onConfirm} className="min-h-14 px-8 text-lg">
              {direction === "entry" ? "Let in" : "Let out"}
            </Button>
          )}
          {turn}
          <Button look="quiet" onClick={onNext} className={refused ? "" : "min-h-14"}>
            {refused ? "Scan the next" : direction === "entry" ? "Do not let in" : "Not now"}
          </Button>
        </div>
      </div>
    </section>
  );
}

function Done({
  passage,
  zone,
  onNext,
}: {
  passage: Schemas["Passage"];
  zone: string;
  onNext: () => void;
}) {
  return (
    <section
      ref={bringIntoView}
      aria-label="Result of the scan"
      className="grid min-h-64 content-center justify-items-start gap-4 rounded-2xl bg-green p-8 text-card"
    >
      <h2 className="text-3xl break-words">
        {passage.full_name} {passage.direction === "entry" ? "is in" : "has left"}
      </h2>
      <p className="text-lg">Recorded at {timeAt(passage.at, zone)}.</p>
      <Button look="quiet" onClick={onNext}>
        Scan the next
      </Button>
    </section>
  );
}

function WithoutScan({
  onLook,
}: {
  onLook: (exception: { pass_number: string; reason: string }) => Promise<void>;
}) {
  const [missing, setMissing] = useState<Record<string, string>>({});
  const form = useForm(async ({ pass_number = "", reason = "" }) => {
    const problems: Record<string, string> = {};
    if (!pass_number) problems.pass_number = "Enter the number of the pass.";
    if (!reason) problems.reason = "Enter a reason.";
    setMissing(problems);
    if (Object.keys(problems).length === 0) await onLook({ pass_number, reason });
  });
  const problems = { ...missing, ...(form.error instanceof ApiError ? form.error.fields : {}) };
  return (
    <form noValidate onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error} />
      <p>
        This replaces only the scan. The pass still has to be valid, and you see the person&apos;s
        photo before you decide.
      </p>
      <Field
        label="Number of the pass"
        hint="It is printed below the code, and reception can look it up."
        name="pass_number"
        autoCapitalize="characters"
        problem={problems.pass_number}
      />
      <TextArea
        label="Why can't the code be scanned?"
        hint="It is kept with your name."
        name="reason"
        rows={3}
        maxLength={300}
        problem={problems.reason}
      />
      <div>
        <Button type="submit" busy={form.busy}>
          Check pass
        </Button>
      </div>
    </form>
  );
}
