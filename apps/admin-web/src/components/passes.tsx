"use client";

import { useQueryClient } from "@tanstack/react-query";
import { IdCard } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Dialog,
  IssuedPasses,
  passWorks,
  RemarkForm,
  useCan,
  SectionTitle,
} from "@gatepass/web-ui";

import { PassDesigns } from "./pass-designs";
import { PassRules } from "./pass-rules";

/** How passes look, how long they are valid, and which ones there are. */
export function Passes() {
  const can = useCan();
  return (
    <>
      <h1 className="text-3xl">Passes</h1>
      <p className="mt-2 max-w-prose text-muted">
        Each visitor gets a pass with a code when their visit is approved. Reception prints a card
        to wear inside.
      </p>
      <PassDesigns />
      {can("settings.manage") && <PassRules />}
      {can("pass.read") && <Issued />}
    </>
  );
}

function Issued() {
  const { session } = useSession();
  const queries = useQueryClient();
  const can = useCan();
  const [asked, setAsked] = useState<Schemas["IssuedPass"]>();
  const close = () => setAsked(undefined);
  return (
    <section aria-labelledby="issued" className="mt-10">
      <SectionTitle id="issued" icon={IdCard} className="mb-4">
        Issued passes
      </SectionTitle>
      <IssuedPasses
        name={(pass) =>
          can("booking.read") ? (
            <Link
              href={`/visits/${pass.booking_id}`}
              className="font-semibold underline-offset-4 hover:underline"
            >
              {pass.full_name}
            </Link>
          ) : (
            <p className="font-semibold">{pass.full_name}</p>
          )
        }
        action={(pass) =>
          can("pass.revoke") &&
          passWorks(pass) && (
            <Button look="quiet" onClick={() => setAsked(pass)}>
              Withdraw<span className="sr-only"> the pass of {pass.full_name}</span>
            </Button>
          )
        }
      />
      {asked && (
        <Dialog title={`Withdraw the pass of ${asked.full_name}?`} onClose={close}>
          <p className="mb-5">
            The code stops working at once, and the visitor gets a message. The visit stays
            approved, and reception can issue a new pass.
          </p>
          <RemarkForm
            label="Reason"
            hint="The visitor does not see it."
            action="Withdraw pass"
            required
            send={async (reason) => {
              await unwrap(
                session.api.POST("/reception/passes/{id}/revoke", {
                  params: { path: { id: asked.id } },
                  body: { reason: reason ?? "" },
                }),
              );
              await queries.invalidateQueries({ queryKey: ["passes"] });
              close();
            }}
          />
        </Dialog>
      )}
    </section>
  );
}
