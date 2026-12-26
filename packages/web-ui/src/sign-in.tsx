"use client";

import { useEffect, useRef, useState, type MouseEvent } from "react";

import { ApiError, createPublicClient, Session, unwrap } from "@gatepass/api-client";
import { SessionProvider, useSession } from "@gatepass/api-client/react";

import { Button, buttonLook, CodeField, Field, Problem } from "./controls";
import { PassCard } from "./pass-card";
import { QrCode } from "./qr-code";
import { useAction, useForm } from "./use-action";

const TENANT_KEY = "gatepass-organization";

/** What the server calls the apps that people sign in to. */
const APPS = { Administration: "admin", Reception: "reception" } as const;
export type StaffAppName = keyof typeof APPS;

/** Every step from the password to a signed-in session. */
export function SignIn({ app }: { app: StaffAppName }) {
  const { status } = useSession();
  const [forgot, setForgot] = useState(false);
  if (status === "mfa_enroll") return <Enroll app={app} />;
  if (status === "mfa_verify") return <Verify app={app} />;
  if (forgot) return <ForgotPassword app={app} onDone={() => setForgot(false)} />;
  return <Password app={app} onForgot={() => setForgot(true)} />;
}

function Password({ app, onForgot }: { app: StaffAppName; onForgot: () => void }) {
  const { session } = useSession();
  const form = useForm(async ({ tenant = "", identifier = "", password = "" }) => {
    await session.signIn({ tenant: tenant.toLowerCase(), identifier, password });
    localStorage.setItem(TENANT_KEY, tenant);
  });
  const company = useAction(async (tenant: string) => {
    const url = await session.startCompanySignIn(tenant.toLowerCase(), APPS[app]);
    localStorage.setItem(TENANT_KEY, tenant);
    location.assign(url);
  });
  function toCompany(event: MouseEvent<HTMLButtonElement>) {
    const tenant = event.currentTarget.form!.elements.namedItem("tenant") as HTMLInputElement;
    if (tenant.reportValidity()) void company.run(tenant.value.trim());
  }
  return (
    <PassCard issuer={`GatePass ${app}`} title="Sign in">
      <form onSubmit={form.onSubmit} className="grid gap-5">
        <Problem error={form.busy ? null : (company.error ?? form.error)} />
        <OrganizationField />
        <Field label="Email or mobile number" name="identifier" autoComplete="username" required />
        <Field
          label="Password"
          name="password"
          type="password"
          autoComplete="current-password"
          required
        />
        <Button type="submit" busy={form.busy}>
          {form.busy ? "Signing in" : "Sign in"}
        </Button>
        <Button look="quiet" busy={company.busy} onClick={toCompany}>
          Use your company account
        </Button>
        <button type="button" onClick={onForgot} className="min-h-11 text-green underline">
          Forgot your password?
        </button>
      </form>
    </PassCard>
  );
}

function OrganizationField() {
  // This form appears only in the browser, after the session has been checked.
  const [saved] = useState(() => localStorage.getItem(TENANT_KEY) ?? "");
  return (
    <Field
      label="Organization ID"
      hint="It is in your invitation."
      name="tenant"
      defaultValue={saved}
      autoCapitalize="none"
      spellCheck={false}
      required
    />
  );
}

function ForgotPassword({ app, onDone }: { app: StaffAppName; onDone: () => void }) {
  const [sent, setSent] = useState(false);
  const form = useForm(async ({ tenant = "", identifier = "" }) => {
    const body = { tenant: tenant.toLowerCase(), identifier };
    await unwrap(createPublicClient("/api/v1").POST("/auth/password/forgot", { body }));
    setSent(true);
  });
  const back = (
    <Button look="quiet" onClick={onDone}>
      Back to sign in
    </Button>
  );
  if (sent) {
    return (
      <PassCard issuer={`GatePass ${app}`} title="Check your messages">
        <p role="status">
          If that account exists, a link to choose a new password is on its way. It works for 30
          minutes.
        </p>
        <div className="mt-6 grid">{back}</div>
      </PassCard>
    );
  }
  return (
    <PassCard issuer={`GatePass ${app}`} title="Get a new password">
      <form onSubmit={form.onSubmit} className="grid gap-5">
        <Problem error={form.error} />
        <OrganizationField />
        <Field label="Email or mobile number" name="identifier" autoComplete="username" required />
        <Button type="submit" busy={form.busy}>
          Send link
        </Button>
        {back}
      </form>
    </PassCard>
  );
}

/** Where Microsoft or Google sends people back to, with a code in the address. */
export function CompanySignIn({ app }: { app: StaffAppName }) {
  const [session] = useState(() => new Session({ baseUrl: "/api/v1", clientType: "web" }));
  return (
    <SessionProvider session={session} fresh>
      <ComingBack app={app} />
    </SessionProvider>
  );
}

function ComingBack({ app }: { app: StaffAppName }) {
  const { session, status } = useSession();
  const [error, setError] = useState<Error>();
  const taken = useRef(false);
  useEffect(() => {
    // The code works once.
    if (taken.current) return;
    taken.current = true;
    const found = new URLSearchParams(location.search);
    history.replaceState(null, "", location.pathname);
    const [state, code] = [found.get("state"), found.get("code")];
    if (state && code) {
      session.finishCompanySignIn(state, code).catch(setError);
      return;
    }
    // eslint-disable-next-line react-hooks/set-state-in-effect -- The server does not read the address.
    setError(
      new ApiError(
        422,
        "COMPANY_SIGN_IN_FAILED",
        "The sign-in with your company account was not completed. Start again.",
      ),
    );
  }, [session]);
  useEffect(() => {
    // A full page load, so that nothing of this page stays. The cookie carries the session.
    if (status === "signed_in") location.replace("/");
  }, [status]);
  if (error) {
    return (
      <PassCard issuer={`GatePass ${app}`} title="You are not signed in">
        <Problem error={error} />
        <a href="/" className={`${buttonLook("primary")} mt-6 w-full`}>
          Back to sign in
        </a>
      </PassCard>
    );
  }
  if (status === "restoring" || status === "signed_in") {
    return <p className="p-8 text-muted">Signing you in</p>;
  }
  return <SignIn app={app} />;
}

function Verify({ app }: { app: StaffAppName }) {
  return (
    <PassCard issuer={`GatePass ${app}`} title="Enter your code">
      <CodeForm hint="Open your authenticator app and enter the 6 digits it shows for GatePass." />
    </PassCard>
  );
}

function CodeForm({ hint }: { hint: string }) {
  const { session } = useSession();
  const form = useForm(({ code = "" }) => session.verifyCode(code.replaceAll(" ", "")));
  const signOut = useAction(() => session.signOut());
  return (
    <form onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error} />
      <CodeField label="Code" hint={hint} />
      <Button type="submit" busy={form.busy}>
        Continue
      </Button>
      <Button look="quiet" busy={signOut.busy} onClick={() => void signOut.run()}>
        Use another account
      </Button>
    </form>
  );
}

function Enroll({ app }: { app: StaffAppName }) {
  const { session } = useSession();
  const [secret, setSecret] = useState<{ secret: string; otpauth_url: string }>();
  const { run, error, busy } = useAction(async () => setSecret(await session.enroll()));
  return (
    <PassCard issuer={`GatePass ${app}`} title="Set up two-step verification">
      <p>
        Your role needs a second step at sign-in. You need an authenticator app, such as Google
        Authenticator or 1Password.
      </p>
      {secret ? (
        <div className="mt-5 grid gap-5">
          <QrCode
            className="mx-auto w-52"
            text={secret.otpauth_url}
            label="QR code for your authenticator app"
          />
          <p>
            Scan this with the app. If you can&apos;t scan, enter this key:{" "}
            <span className="font-semibold break-all">
              {secret.secret.replace(/(.{4})/g, "$1 ")}
            </span>
          </p>
          <CodeForm hint="Enter the 6 digits that the app shows." />
        </div>
      ) : (
        <div className="mt-5 grid gap-5">
          <Problem error={error} />
          <Button busy={busy} onClick={() => void run()}>
            Show the QR code
          </Button>
        </div>
      )}
    </PassCard>
  );
}

/** The page that invitation and reset links open. */
export function SetPassword({ app }: { app: StaffAppName }) {
  const [token, setToken] = useState<string>();
  const [done, setDone] = useState(false);
  useEffect(() => {
    // Take the token out of the address bar and the history.
    const found = new URLSearchParams(location.hash.slice(1)).get("token");
    if (found === null) return;
    history.replaceState(null, "", location.pathname);
    // eslint-disable-next-line react-hooks/set-state-in-effect -- The server never sees the fragment.
    setToken(found);
  }, []);
  const form = useForm(async ({ password = "", repeated = "" }) => {
    if (password !== repeated) {
      throw new ApiError(422, "MISMATCH", "The two passwords are different. Enter them again.");
    }
    if (!token)
      throw new ApiError(422, "INVALID_LINK", "Open this page with the link you were sent.");
    await unwrap(
      createPublicClient("/api/v1").POST("/auth/password/set", { body: { token, password } }),
    );
    setDone(true);
  });
  if (done) {
    return (
      <PassCard issuer={`GatePass ${app}`} title="Password saved">
        <p role="status">You can now sign in with it. Other devices have been signed out.</p>
        {/* A full page load, so that nothing of this page stays in memory. */}
        <a
          href="/"
          className="mt-6 flex min-h-11 items-center justify-center rounded-lg bg-green font-semibold text-card"
        >
          Sign in
        </a>
      </PassCard>
    );
  }
  const fields = form.error instanceof ApiError ? form.error.fields : {};
  return (
    <PassCard issuer={`GatePass ${app}`} title="Choose a password">
      <form onSubmit={form.onSubmit} className="grid gap-5">
        <Problem error={form.error} />
        <Field
          label="New password"
          hint="At least 12 characters. A few unrelated words work well."
          name="password"
          type="password"
          autoComplete="new-password"
          minLength={12}
          maxLength={128}
          problem={fields.password}
          required
        />
        <Field
          label="Repeat it"
          name="repeated"
          type="password"
          autoComplete="new-password"
          required
        />
        <Button type="submit" busy={form.busy}>
          Save password
        </Button>
      </form>
    </PassCard>
  );
}
