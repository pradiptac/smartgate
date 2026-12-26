import { useState } from "react";
import { Linking, Text } from "react-native";

import { useSession } from "@gatepass/api-client/react";

import { Button, Field, Problem, styles, useAction } from "./controls";
import { PassScreen } from "./pass-screen";

/** Every step from the password to a signed-in session. */
export function SignInScreen({ app }: { app: string }) {
  const { session, status } = useSession();
  if (status === "offline") {
    return (
      <PassScreen issuer={app} title="GatePass can't be reached">
        <Text style={styles.body}>Check your connection. You are still signed in.</Text>
        <Button label="Try again" onPress={() => void session.restore()} />
      </PassScreen>
    );
  }
  if (status === "outdated") {
    return (
      <PassScreen issuer={app} title="Update the app">
        <Text style={styles.body}>
          This version is too old to be used safely. Get the new one where you got the app: in the
          App Store, in the Play Store, or from your organization. You stay signed in.
        </Text>
        <Button label="Try again" onPress={() => void session.restore()} />
      </PassScreen>
    );
  }
  if (status === "mfa_verify") {
    return (
      <PassScreen issuer={app} title="Enter your code">
        <CodeForm hint="The 6 digits your authenticator app shows for GatePass." />
      </PassScreen>
    );
  }
  if (status === "mfa_enroll") return <Enroll app={app} />;
  return <Password app={app} />;
}

function Password({ app }: { app: string }) {
  const { session } = useSession();
  const [tenant, setTenant] = useState("");
  const [identifier, setIdentifier] = useState("");
  const [password, setPassword] = useState("");
  const { run, busy, problem } = useAction(() =>
    session.signIn({
      tenant: tenant.trim().toLowerCase(),
      identifier: identifier.trim(),
      password,
    }),
  );
  return (
    <PassScreen issuer={app} title="Sign in">
      <Problem message={problem} />
      <Field
        label="Organization ID"
        hint="It is in your invitation."
        value={tenant}
        onChangeText={setTenant}
        returnKeyType="next"
      />
      <Field
        label="Email or mobile number"
        value={identifier}
        onChangeText={setIdentifier}
        autoComplete="username"
        keyboardType="email-address"
        returnKeyType="next"
      />
      <Field
        label="Password"
        value={password}
        onChangeText={setPassword}
        autoComplete="current-password"
        secureTextEntry
        returnKeyType="go"
        onSubmitEditing={run}
      />
      <Button label={busy ? "Signing in" : "Sign in"} busy={busy} onPress={run} />
    </PassScreen>
  );
}

function CodeForm({ hint }: { hint: string }) {
  const { session } = useSession();
  const [code, setCode] = useState("");
  const { run, busy, problem } = useAction(() => session.verifyCode(code.replaceAll(" ", "")));
  return (
    <>
      <Problem message={problem} />
      <Field
        label="Code"
        hint={hint}
        value={code}
        onChangeText={setCode}
        autoComplete="one-time-code"
        keyboardType="number-pad"
        maxLength={7}
      />
      <Button label="Continue" busy={busy} onPress={run} />
      <Button label="Use another account" look="quiet" onPress={() => void session.signOut()} />
    </>
  );
}

function Enroll({ app }: { app: string }) {
  const { session } = useSession();
  const [secret, setSecret] = useState<{ secret: string; otpauth_url: string }>();
  const { run, busy, problem } = useAction(async () => setSecret(await session.enroll()));
  // Where no app can open the link, the key on the screen still works.
  const openApp = () => void Linking.openURL(secret!.otpauth_url).catch(() => undefined);
  return (
    <PassScreen issuer={app} title="Set up two-step verification">
      <Text style={styles.body}>
        Your role needs a second step at sign-in. You need an authenticator app, such as Google
        Authenticator or 1Password.
      </Text>
      {secret ? (
        <>
          <Button label="Add to authenticator app" look="quiet" onPress={openApp} />
          <Text style={styles.body}>Or enter this key in the app:</Text>
          <Text selectable style={styles.label}>
            {secret.secret.replace(/(.{4})/g, "$1 ").trim()}
          </Text>
          <CodeForm hint="The 6 digits that the app shows." />
        </>
      ) : (
        <>
          <Problem message={problem} />
          <Button label="Show the key" busy={busy} onPress={run} />
        </>
      )}
    </PassScreen>
  );
}
