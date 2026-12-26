import { useQuery } from "@tanstack/react-query";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { useWords } from "@gatepass/language/react";

import { Button, Problem, reason, useAction } from "./controls";
import { Fact, Note, Rows } from "./list";

export function useMe() {
  const { session } = useSession();
  return useQuery({
    queryKey: ["me"],
    queryFn: () => unwrap(session.api.GET("/auth/me")),
    staleTime: 60_000,
  });
}

/** Hides what somebody can't do. The server decides, whatever an app shows. */
export function useCan() {
  const me = useMe();
  return (permission: string) => me.data?.permissions.includes(permission) ?? false;
}

/** Who is signed in, and the way out. */
export function AccountDetails() {
  const { session } = useSession();
  const me = useMe();
  const { t } = useWords();
  const signOut = useAction(() => session.signOut());
  return (
    <>
      {me.data && (
        <Rows>
          <Fact name={t("Name")}>{me.data.display_name}</Fact>
          <Fact name={t("Organization")}>{me.data.tenant.name}</Fact>
          <Fact name={t("Roles")}>
            {me.data.roles.map((role) => role.name).join(", ") ||
              t("No role yet. Ask an administrator.")}
          </Fact>
        </Rows>
      )}
      {me.isPending && <Note>{t("Loading your account")}</Note>}
      <Problem message={reason(me.error)} />
      {me.error && <Button label={t("Try again")} onPress={() => void me.refetch()} />}
      <Button label={t("Sign out")} look="quiet" busy={signOut.busy} onPress={signOut.run} />
    </>
  );
}
