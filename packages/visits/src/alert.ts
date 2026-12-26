import type { Schemas } from "@gatepass/api-client";

type Kind = Schemas["AlertKind"];

export const alertName: Record<Kind, string> = {
  emergency: "Emergency",
  all_clear: "All clear",
};

/** What stands in the field at first. In an emergency nobody has time to find words. */
export const alertUsuals: Record<Kind, string> = {
  emergency:
    "Leave the building now by the nearest exit and go to the assembly point. Do not use the lifts.",
  all_clear: "The emergency is over. You can go back in.",
};

const some = (n: number, one: string, many: string) => (n === 1 ? `1 ${one}` : `${n} ${many}`);

export const peopleTold = ({ staff, visitors }: { staff: number; visitors: number }) =>
  `${some(staff, "employee", "employees")} and ${some(visitors, "visitor", "visitors")}`;
