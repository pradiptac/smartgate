import { useState, type ReactNode } from "react";
import { Linking, Text } from "react-native";

import { useSession } from "@gatepass/api-client/react";
import { useWords } from "@gatepass/language/react";

import { Button, Field, Problem, styles, useAction } from "./controls";
import { PassScreen } from "./pass-screen";

/** Every step from the password to a signed-in session. */
export function SignInScreen({
  app,
  children,
}: {
  app: string;
  /** What stands below the form, such as the choice of a language. */
  children?: ReactNode;
}) {
  const { session, status } = useSession();
  const { t } = useWords();
  if (status === "offline") {
    return (
      <PassScreen issuer={app} title={t("GatePass can't be reached")}>
        <Text style={styles.body}>{t("Check your connection. You are still signed in.")}</Text>
        <Button label={t("Try again")} onPress={() => void session.restore()} />
      </PassScreen>
    );
  }
  if (status === "outdated") {
    return (
      <PassScreen issuer={app} title={t("Update the app")}>
        <Text style={styles.body}>
          {t(
            "This version is too old to be used safely. Get the new one where you got the app: in the App Store, in the Play Store, or from your organization. You stay signed in.",
          )}
        </Text>
        <Button label={t("Try again")} onPress={() => void session.restore()} />
      </PassScreen>
    );
  }
  if (status === "mfa_verify") {
    return (
      <PassScreen issuer={app} title={t("Enter your code")}>
        <CodeForm hint={t("The 6 digits your authenticator app shows for GatePass.")} />
      </PassScreen>
    );
  }
  if (status === "mfa_enroll") return <Enroll app={app} />;
  return <Password app={app}>{children}</Password>;
}

function Password({ app, children }: { app: string; children: ReactNode }) {
  const { t } = useWords();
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
    <PassScreen issuer={app} title={t("Sign in")}>
      <Problem message={problem} />
      <Field
        label={t("Organization ID")}
        hint={t("It is in your invitation.")}
        value={tenant}
        onChangeText={setTenant}
        returnKeyType="next"
      />
      <Field
        label={t("Email or mobile number")}
        value={identifier}
        onChangeText={setIdentifier}
        autoComplete="username"
        keyboardType="email-address"
        returnKeyType="next"
      />
      <Field
        label={t("Password")}
        value={password}
        onChangeText={setPassword}
        autoComplete="current-password"
        secureTextEntry
        returnKeyType="go"
        onSubmitEditing={run}
      />
      <Button label={t(busy ? "Signing in" : "Sign in")} busy={busy} onPress={run} />
      {children}
    </PassScreen>
  );
}

function CodeForm({ hint }: { hint: string }) {
  const { t } = useWords();
  const { session } = useSession();
  const [code, setCode] = useState("");
  const { run, busy, problem } = useAction(() => session.verifyCode(code.replaceAll(" ", "")));
  return (
    <>
      <Problem message={problem} />
      <Field
        label={t("Code")}
        hint={hint}
        value={code}
        onChangeText={setCode}
        autoComplete="one-time-code"
        keyboardType="number-pad"
        maxLength={7}
      />
      <Button label={t("Continue")} busy={busy} onPress={run} />
      <Button
        label={t("Use another account")}
        look="quiet"
        onPress={() => void session.signOut()}
      />
    </>
  );
}

function Enroll({ app }: { app: string }) {
  const { t } = useWords();
  const { session } = useSession();
  const [secret, setSecret] = useState<{ secret: string; otpauth_url: string }>();
  const { run, busy, problem } = useAction(async () => setSecret(await session.enroll()));
  // Where no app can open the link, the key on the screen still works.
  const openApp = () => void Linking.openURL(secret!.otpauth_url).catch(() => undefined);
  return (
    <PassScreen issuer={app} title={t("Set up two-step verification")}>
      <Text style={styles.body}>
        {t(
          "Your role needs a second step at sign-in. You need an authenticator app, such as Google Authenticator or 1Password.",
        )}
      </Text>
      {secret ? (
        <>
          <Button label={t("Add to authenticator app")} look="quiet" onPress={openApp} />
          <Text style={styles.body}>{t("Or enter this key in the app:")}</Text>
          <Text selectable style={styles.label}>
            {secret.secret.replace(/(.{4})/g, "$1 ").trim()}
          </Text>
          <CodeForm hint={t("The 6 digits that the app shows.")} />
        </>
      ) : (
        <>
          <Problem message={problem} />
          <Button label={t("Show the key")} busy={busy} onPress={run} />
        </>
      )}
    </PassScreen>
  );
}
