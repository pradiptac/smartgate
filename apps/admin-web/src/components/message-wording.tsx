"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, Dialog, Field, Problem, TextArea, useAction, useForm } from "@gatepass/web-ui";

import { filled, messageNames } from "./message-words";

type Wording = Schemas["MessageWording"];
type Channel = "email" | "sms";

const channelNames: Record<Channel, string> = { email: "Email", sms: "Text message" };

/** What the messages about visits say. */
export function MessageWording() {
  const { session } = useSession();
  const [open, setOpen] = useState<{ wording: Wording; channel: Channel }>();
  const list = useQuery({
    queryKey: ["message-wordings"],
    queryFn: () => unwrap(session.api.GET("/admin/message-wordings")),
  });
  return (
    <>
      <p>
        <Link href="/messages" className="text-green underline underline-offset-4">
          Messages
        </Link>
      </p>
      <h1 className="mt-2 text-4xl">What messages say</h1>
      <p className="mt-3 max-w-prose text-muted">
        GatePass adds the time, the place, any remark and the links by itself. Verification codes
        and password links always have the same text.
      </p>
      <div className="mt-6">
        <Problem error={list.error} />
        {list.isPending && <p className="text-muted">Loading messages</p>}
      </div>
      {(["visitor", "employee"] as const).map((audience) => {
        const wordings = list.data?.items.filter((one) => one.audience === audience) ?? [];
        if (wordings.length === 0) return null;
        return (
          <section key={audience} aria-labelledby={audience} className="mt-10">
            <h2 id={audience} className="text-2xl">
              {audience === "visitor" ? "To visitors" : "To employees"}
            </h2>
            <ul className="mt-3 divide-y divide-line border-y border-line bg-card">
              {wordings.map((wording) => (
                <li
                  key={wording.key}
                  className="flex flex-wrap items-center gap-x-6 gap-y-3 px-4 py-3"
                >
                  <div className="min-w-0 flex-1 basis-80">
                    <p className="font-semibold">{messageNames[wording.key] ?? wording.key}</p>
                    <p className="break-words text-muted">
                      {filled((wording.email ?? wording.default).text)}
                    </p>
                  </div>
                  <div className="flex flex-wrap gap-3">
                    {(["email", "sms"] as const).map((channel) => (
                      <Button
                        key={channel}
                        look="quiet"
                        aria-label={`${channelNames[channel]}: ${messageNames[wording.key]}${wording[channel] ? ", changed" : ""}`}
                        onClick={() => setOpen({ wording, channel })}
                      >
                        {channelNames[channel]}
                        {wording[channel] && (
                          <span className="font-normal text-green"> (changed)</span>
                        )}
                      </Button>
                    ))}
                  </div>
                </li>
              ))}
            </ul>
          </section>
        );
      })}
      {open && <Editor {...open} onClose={() => setOpen(undefined)} />}
    </>
  );
}

function Editor({
  wording,
  channel,
  onClose,
}: {
  wording: Wording;
  channel: Channel;
  onClose: () => void;
}) {
  const { session } = useSession();
  const queries = useQueryClient();
  const own = wording[channel];
  const [subject, setSubject] = useState((own ?? wording.default).subject);
  const [text, setText] = useState((own ?? wording.default).text);
  const path = { key: wording.key, channel };
  const done = async () => {
    await queries.invalidateQueries({ queryKey: ["message-wordings"] });
    onClose();
  };
  const form = useForm(async () => {
    const body = { subject: channel === "email" ? subject : "", text };
    await unwrap(
      session.api.PUT("/admin/message-wordings/{key}/{channel}", { params: { path }, body }),
    );
    await done();
  });
  const reset = useAction(async () => {
    await unwrap(
      session.api.DELETE("/admin/message-wordings/{key}/{channel}", { params: { path } }),
    );
    await done();
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <Dialog title={`${messageNames[wording.key]}: ${channelNames[channel]}`} onClose={onClose}>
      <form noValidate onSubmit={form.onSubmit} className="grid gap-5">
        <Problem error={form.error ?? reset.error} />
        {channel === "email" && (
          <Field
            label="Subject"
            maxLength={120}
            value={subject}
            onChange={(event) => setSubject(event.target.value)}
            problem={problems.subject}
          />
        )}
        <TextArea
          label="Text"
          hint={`These are filled in: ${wording.placeholders.map((name) => `{${name}}`).join(" ")}`}
          rows={4}
          maxLength={channel === "sms" ? 300 : 1000}
          value={text}
          onChange={(event) => setText(event.target.value)}
          problem={problems.text}
        />
        <div className="rounded-lg border-l-4 border-strap bg-concrete px-4 py-3">
          <p className="text-sm text-muted">For example</p>
          {channel === "email" && <p className="font-semibold break-words">{filled(subject)}</p>}
          <p className="break-words">{filled(text)}</p>
        </div>
        <div className="flex flex-wrap gap-3">
          <Button type="submit" busy={form.busy}>
            Save text
          </Button>
          {own && (
            <Button look="quiet" busy={reset.busy} onClick={() => void reset.run()}>
              Use the usual text
            </Button>
          )}
          <Button look="quiet" onClick={onClose}>
            Cancel
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
