"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  alertName,
  alertUsuals,
  Button,
  Dialog,
  momentAt,
  peopleTold,
  Problem,
  Select,
  TextArea,
  useCan,
  useForm,
} from "../index";

type Kind = Schemas["AlertKind"];

/** The latest alerts, and for those who may, a way to send one. */
export function Alerts({ places }: { places: { id: string; name: string }[] }) {
  const { session } = useSession();
  const can = useCan();
  const [open, setOpen] = useState(false);
  const [told, setTold] = useState<string>();
  const list = useQuery({
    queryKey: ["alerts"],
    queryFn: () => unwrap(session.api.GET("/gate/emergency-alerts")),
    refetchInterval: 15_000,
  });
  const alerts = list.data?.items.slice(0, 3) ?? [];
  const maySend = can("emergency.alert");
  if (!maySend && alerts.length === 0) return null;
  return (
    <section aria-labelledby="alerts" className="mt-8 print:hidden">
      <h2 id="alerts" className="text-2xl">
        Alerts
      </h2>
      {maySend && (
        <div className="mt-3 flex flex-wrap items-center gap-4">
          <Button onClick={() => setOpen(true)}>Send alert</Button>
          <p role="status" className="text-green">
            {told}
          </p>
        </div>
      )}
      {alerts.length > 0 && (
        <ul className="mt-4 divide-y divide-line border-y border-line bg-card">
          {alerts.map((alert) => (
            <li key={alert.id} className="px-4 py-3">
              <p className="break-words">
                <span className="font-semibold">
                  {alertName[alert.kind]}, {alert.location_name}:
                </span>{" "}
                {alert.message}
              </p>
              <p className="text-sm text-muted">
                {momentAt(alert.at, alert.timezone)}, sent by {alert.sent_by} to {peopleTold(alert)}
              </p>
            </li>
          ))}
        </ul>
      )}
      {open && (
        <SendAlert
          places={places}
          onClose={() => setOpen(false)}
          onSent={(text) => {
            setTold(text);
            setOpen(false);
          }}
        />
      )}
    </section>
  );
}

function SendAlert({
  places,
  onClose,
  onSent,
}: {
  places: { id: string; name: string }[];
  onClose: () => void;
  onSent: (text: string) => void;
}) {
  const { session } = useSession();
  const queries = useQueryClient();
  // Whoever is in a hurry presses twice. The server sends one key once.
  const [key] = useState(() => crypto.randomUUID());
  const [kind, setKind] = useState<Kind>("emergency");
  const [message, setMessage] = useState<string>(alertUsuals.emergency);
  const form = useForm(async (values) => {
    const sent = await unwrap(
      session.api.POST("/gate/emergency-alerts", {
        params: { header: { "Idempotency-Key": key } },
        body: { location_id: values.location_id!, kind, message: message.trim() },
      }),
    );
    await queries.invalidateQueries({ queryKey: ["alerts"] });
    onSent(`Alert sent to ${peopleTold(sent)}.`);
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <Dialog title="Send an alert" onClose={onClose}>
      <form noValidate onSubmit={form.onSubmit} className="grid gap-5">
        <Problem error={form.error} />
        <p>
          Everybody who works at the location, everybody with a visitor there and the visitors
          inside get it in the app, by email and by text message. It does not call the fire brigade
          or the police.
        </p>
        <Select
          label="What it is"
          value={kind}
          onChange={(event) => {
            const next = event.target.value as Kind;
            if (message === alertUsuals[kind]) setMessage(alertUsuals[next]);
            setKind(next);
          }}
        >
          <option value="emergency">{alertName.emergency}</option>
          <option value="all_clear">{alertName.all_clear}</option>
        </Select>
        <Select label="Location" name="location_id">
          {places.map((place) => (
            <option key={place.id} value={place.id}>
              {place.name}
            </option>
          ))}
        </Select>
        <TextArea
          label="What to do"
          hint="It shows on locked phones, so name no visitor."
          rows={3}
          maxLength={300}
          value={message}
          onChange={(event) => setMessage(event.target.value)}
          problem={problems.message}
        />
        <div className="flex flex-wrap gap-3">
          <Button type="submit" busy={form.busy}>
            Send alert
          </Button>
          <Button look="quiet" onClick={onClose}>
            Cancel
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
