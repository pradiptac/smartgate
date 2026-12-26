import { PassCard } from "@gatepass/web-ui";

import { serverWords } from "@/components/language";

export default async function NotFound() {
  const { t } = await serverWords();
  return (
    <PassCard issuer="GatePass" title={t("No visitor page here")}>
      <p>
        {t(
          "Check the link for typing mistakes, or ask the person you are visiting to send it again.",
        )}
      </p>
    </PassCard>
  );
}
