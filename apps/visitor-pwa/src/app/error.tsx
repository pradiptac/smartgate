"use client";

import { useWords } from "@gatepass/language/react";
import { Button, PassCard } from "@gatepass/web-ui";

export default function ErrorPage({ reset }: { reset: () => void }) {
  const { t } = useWords();
  return (
    <PassCard issuer="GatePass" title={t("This page didn't load")}>
      <p>{t("The connection may have dropped.")}</p>
      <div className="mt-6 grid">
        <Button onClick={reset}>{t("Try again")}</Button>
      </div>
    </PassCard>
  );
}
