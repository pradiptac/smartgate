import type { Schemas } from "@gatepass/api-client";

type Subscription = Schemas["Subscription"];
type Limit = Subscription["limits"][number];

const names: Record<Limit["key"], string> = {
  max_employees: "Active employees",
  max_locations: "Active locations",
  max_gates: "Active gates",
  max_operators: "People at desks and gates",
  monthly_visitors: "Visitors this month",
  storage_gb: "Documents and photographs",
};

export const featureNames: Record<Subscription["features"][number]["key"], string> = {
  advanced_reports: "Reports by person, department, location and gate",
  custom_branding: "Your own pass designs",
};

const whole = new Intl.NumberFormat();
const exact = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 });

/** A size of files, in the unit in which people talk about it. */
export const size = (bytes: number) =>
  bytes >= 1e9
    ? `${exact.format(bytes / 1e9)} GB`
    : bytes >= 1e6
      ? `${exact.format(bytes / 1e6)} MB`
      : `${whole.format(Math.ceil(bytes / 1e3))} KB`;

/** One line of the table about what is used. */
export function usage({ key, used, included, firm }: Limit) {
  const show = key === "storage_gb" ? size : whole.format;
  const note =
    included === null || used < included
      ? undefined
      : !firm
        ? used > included
          ? "More than your plan includes. Nothing stops, and visitors still come in."
          : undefined
        : used > included
          ? "More than your plan includes. They all keep working, but you can’t add more."
          : "All used. Deactivate one to add another.";
  return {
    name: names[key],
    used: show(used),
    included: included === null ? "No limit" : show(included),
    share: included ? Math.min(used / included, 1) : undefined,
    note,
  };
}

/** The last day before a moment, which is often midnight. */
const day = (at: string) =>
  new Intl.DateTimeFormat(undefined, { dateStyle: "long" }).format(Date.parse(at) - 1);

/** How the subscription stands, and what that means. */
export function standing({ state, plan, ends_at: ends, grace_until: grace }: Subscription) {
  const goesOn =
    "People with a pass still come in and leave, and you can read and take out every record. Nothing is deleted.";
  if (state === "ended") {
    return {
      title: "Your subscription has ended",
      text: `Nobody can book new visits, or add employees, locations and gates. ${goesOn} Renew it to go on as before.`,
    };
  }
  if (state === "grace") {
    return {
      title: `Your subscription needs to be renewed by ${day(grace!)}`,
      text: `Everything works as before until then. After that nobody can book new visits. ${goesOn}`,
    };
  }
  if (state === "unlimited") {
    return { title: "No limits", text: "Your organization uses GatePass without a plan." };
  }
  return {
    title: `${plan}${state === "trial" ? ", trial" : ""}`,
    text: `${state === "trial" ? "You can try it" : "Paid"} until ${day(ends!)}.`,
  };
}

export const monthName = (month: string) =>
  new Intl.DateTimeFormat(undefined, { month: "long", year: "numeric", timeZone: "UTC" }).format(
    new Date(`${month}-01T00:00:00Z`),
  );
