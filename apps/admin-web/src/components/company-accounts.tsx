"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound } from "lucide-react";
import { useState } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Dialog,
  Field,
  Problem,
  Saved,
  Select,
  useAction,
  useForm,
  SectionTitle,
} from "@gatepass/web-ui";

type Provider = Schemas["CompanyProvider"];

const names: Record<Provider, string> = {
  microsoft: "Microsoft (Entra ID)",
  google: "Google Workspace",
};

/** Lets people sign in with the account that they have at work. */
export function CompanyAccounts() {
  const { session } = useSession();
  const queries = useQueryClient();
  const [saved, setSaved] = useState("");
  const settings = useQuery({
    queryKey: ["company-sign-in"],
    queryFn: () => unwrap(session.api.GET("/admin/company-sign-in")),
  });
  const done = async (message: string) => {
    await queries.invalidateQueries({ queryKey: ["company-sign-in"] });
    setSaved(message);
  };
  return (
    <section aria-labelledby="company-accounts" className="mt-10">
      <SectionTitle id="company-accounts" icon={KeyRound}>
        Company accounts
      </SectionTitle>
      <p className="mt-2 max-w-prose text-muted">
        People can sign in here and at reception with their Microsoft or Google account from work.
        They still need an account in GatePass, with the same email address. Passwords keep working,
        and the mobile apps use them.
      </p>
      <Problem error={settings.error} />
      {settings.data && (
        <div className="panel mt-4 max-w-2xl">
          <Registration
            // Starts again from what is stored after each save.
            key={settings.dataUpdatedAt}
            current={settings.data.current ?? undefined}
            addresses={settings.data.return_urls}
            onChange={done}
          />
          <div className={saved ? "mt-4" : undefined}>
            <Saved>{saved}</Saved>
          </div>
        </div>
      )}
    </section>
  );
}

function Registration({
  current,
  addresses,
  onChange,
}: {
  current?: Schemas["CompanySignIn"];
  addresses: string[];
  onChange: (message: string) => Promise<void>;
}) {
  const { session } = useSession();
  const [provider, setProvider] = useState<Provider>(current?.provider ?? "microsoft");
  const [stopping, setStopping] = useState(false);
  const form = useForm(async ({ directory = "", client_id = "", client_secret = "" }) => {
    const body = { provider, directory, client_id, client_secret };
    await unwrap(session.api.PUT("/admin/company-sign-in", { body }));
    await onChange("Saved. Sign out and try it before you tell others.");
  });
  const stop = useAction(async () => {
    await unwrap(session.api.DELETE("/admin/company-sign-in"));
    setStopping(false);
    await onChange("Company accounts no longer work here.");
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <form noValidate onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error} />
      <Select
        label="Where your people have their accounts"
        value={provider}
        onChange={(event) => setProvider(event.target.value as Provider)}
      >
        {Object.entries(names).map(([key, name]) => (
          <option key={key} value={key}>
            {name}
          </option>
        ))}
      </Select>
      <div>
        <p className="font-semibold">Addresses to register there</p>
        <p className="text-muted">
          Your IT registers GatePass as a web application with these redirect addresses, and gets
          the details for the fields below.
        </p>
        <ul className="mt-2 grid gap-1 font-mono text-sm break-all">
          {addresses.map((address) => (
            <li key={address}>{address}</li>
          ))}
        </ul>
      </div>
      <Field
        key={provider}
        label={provider === "microsoft" ? "Directory (tenant) ID" : "Domain"}
        hint={
          provider === "microsoft"
            ? "On the overview page of the registration."
            : "Of your Google Workspace, like example.com."
        }
        name="directory"
        defaultValue={current?.provider === provider ? current.directory : ""}
        autoCapitalize="none"
        spellCheck={false}
        problem={problems.directory}
      />
      <Field
        label={provider === "microsoft" ? "Application (client) ID" : "Client ID"}
        name="client_id"
        defaultValue={current?.client_id}
        autoCapitalize="none"
        spellCheck={false}
        problem={problems.client_id}
      />
      <Field
        label="Client secret"
        hint={
          current
            ? "Leave this empty to keep the secret that is saved. Nobody can read it here."
            : "The value of the secret, not its ID. Nobody can read it here later."
        }
        name="client_secret"
        type="password"
        autoComplete="off"
        problem={problems.client_secret}
      />
      <div className="flex flex-wrap gap-3">
        <Button type="submit" busy={form.busy}>
          {current ? "Save changes" : "Turn on company accounts"}
        </Button>
        {current && (
          <Button look="quiet" onClick={() => setStopping(true)}>
            Turn off
          </Button>
        )}
      </div>
      {stopping && (
        <Dialog title="Turn off company accounts?" onClose={() => setStopping(false)}>
          <Problem error={stop.error} />
          <p className="mt-2">
            From then on people sign in with their GatePass password. Whoever has none asks for one
            with “Forgot your password?”. Nobody is signed out.
          </p>
          <div className="mt-6 flex flex-wrap gap-3">
            <Button look="danger" busy={stop.busy} onClick={() => void stop.run()}>
              Turn off
            </Button>
            <Button look="quiet" onClick={() => setStopping(false)}>
              Cancel
            </Button>
          </div>
        </Dialog>
      )}
    </form>
  );
}
