"use client";

import QRCode from "qrcode";
import { useEffect, useState } from "react";

import { ApiError, createPublicClient, unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

import { Button, CodeField, Field, Problem } from "./controls";
import { PassCard } from "./pass-card";
import { useAction, useForm } from "./use-action";

const TENANT_KEY = "gatepass-organization";

/** Every step from the password to a signed-in session. */
export function SignIn({ app }: { app: string }) {
  const { status } = useSession();
  const [forgot, setForgot] = useState(false);
  if (status === "mfa_enroll") return <Enroll app={app} />;
  if (status === "mfa_verify") return <Verify app={app} />;
  if (forgot) return <ForgotPassword app={app} onDone={() => setForgot(false)} />;
  return <Password app={app} onForgot={() => setForgot(true)} />;
}

function Password({ app, onForgot }: { app: string; onForgot: () => void }) {
  const { session } = useSession();
  const form = useForm(async ({ tenant = "", identifier = "", password = "" }) => {
    await session.signIn({ tenant: tenant.toLowerCase(), identifier, password });
    localStorage.setItem(TENANT_KEY, tenant);
  });
  return (
    <PassCard issuer={`GatePass ${app}`} title="Sign in">
      <form onSubmit={form.onSubmit} className="grid gap-5">
        <Problem error={form.error} />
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

function ForgotPassword({ app, onDone }: { app: string; onDone: () => void }) {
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

function Verify({ app }: { app: string }) {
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

function Enroll({ app }: { app: string }) {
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
          <QrCode text={secret.otpauth_url} label="QR code for your authenticator app" />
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

function QrCode({ text, label }: { text: string; label: string }) {
  const { size, data } = QRCode.create(text).modules;
  let path = "";
  data.forEach((dark, i) => {
    if (dark) path += `M${i % size} ${Math.floor(i / size)}h1v1h-1z`;
  });
  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`-2 -2 ${size + 4} ${size + 4}`}
      className="mx-auto w-52"
    >
      <path d={path} />
    </svg>
  );
}

/** The page that invitation and reset links open. */
export function SetPassword({ app }: { app: string }) {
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
