import { PassCard } from "@gatepass/web-ui";

import { serverWords } from "@/components/language";

export default async function Home() {
  const { t } = await serverWords();
  return (
    <PassCard issuer="GatePass" title={t("Open the link you were sent")}>
      <p>
        {t(
          "Each organization has its own visitor page. Use the link in your invitation, or ask the person you are visiting for it.",
        )}
      </p>
    </PassCard>
  );
}
