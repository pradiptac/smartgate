import type { Schemas } from "@gatepass/api-client";
import { english, type Text, type Words } from "@gatepass/language";

type Kind = Schemas["AlertKind"];

export const alertName: Record<Kind, Text> = {
  emergency: "Emergency",
  all_clear: "All clear",
};

/** What stands in the field at first. In an emergency nobody has time to find words. */
export const alertUsuals: Record<Kind, Text> = {
  emergency:
    "Leave the building now by the nearest exit and go to the assembly point. Do not use the lifts.",
  all_clear: "The emergency is over. You can go back in.",
};

/**
 * The usual message in the language of whoever sends it. Others at the place may not read that
 * language, so the English text follows.
 */
export const alertDraft = (kind: Kind, { language, t }: Words) =>
  language === "en" ? alertUsuals[kind] : `${t(alertUsuals[kind])} ${alertUsuals[kind]}`;

export const peopleTold = (
  { staff, visitors }: { staff: number; visitors: number },
  { t } = english,
) =>
  t("{staff} and {visitors}", {
    staff: staff === 1 ? t("1 employee") : t("{number} employees", { number: staff }),
    visitors: visitors === 1 ? t("1 visitor") : t("{number} visitors", { number: visitors }),
  });
