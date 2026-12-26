/** The things that an entry can be about, by the name that the server gives them. */
export const subjects: Record<string, string> = {
  booking: "Visits",
  visit: "Coming and leaving",
  visitor: "Visitors",
  visitor_document: "Identity documents",
  restriction: "Restrictions",
  pass: "Passes",
  pass_template: "Pass designs",
  employee: "Employees",
  user: "Accounts and roles of people",
  role: "Roles",
  session: "Sign-ins",
  device: "Gate devices",
  gate: "Gates",
  company: "Companies",
  location: "Locations",
  building: "Buildings",
  floor: "Floors",
  department: "Departments",
  visitor_category: "Types of visit",
  message: "Messages",
  report: "Reports",
  data_export: "Copies of all records",
  tenant: "Settings and the organization",
};

const sentences: Record<string, string> = {
  "auth.login": "signed in",
  "auth.login_failed": "failed to sign in",
  "auth.password_accepted": "entered the right password and still had to confirm it is them",
  "auth.company_account_accepted": "signed in with a company account",
  "auth.password_reset_requested": "was asked to set a new password",
  "auth.password_set": "set a new password",
  "auth.mfa_enrolled": "set up two-step verification",
  "auth.session_revoked": "signed out another device",
  "auth.refresh_token_reuse": "was signed out, because a sign-in was used twice",
  "emergency.alert_sent": "sent an emergency alert",
  "emergency.register_opened": "opened the emergency register",
  "gate.pass_shown": "scanned a pass",
  "data_export.requested": "asked for a copy of all records",
  "data_export.downloaded": "downloaded a copy of all records",
  "report.exported": "took out a report as a file",
  "settings.booking_policy_updated": "changed the booking rules",
  "message.retried": "had a message sent again",
  "settings.message_wording_updated": "changed what a message says",
  "settings.company_sign_in_removed": "stopped sign-in with company accounts",
  "settings.company_sign_in_updated": "changed the sign-in with company accounts",
  "settings.pass_policy_updated": "changed when passes work",
  "settings.visitor_policy_updated": "changed the rules for visitors",
  "user.company_account_forgotten": "let somebody connect another company account",
  "user.company_account_linked": "used their company account for the first time",
  "user.joined": "joined with a company account",
  "user.mfa_reset": "reset somebody’s two-step verification",
  "user.roles_changed": "changed somebody’s roles",
  "user.signed_out": "signed somebody out everywhere",
  "visit.checked_in": "let a visitor in",
  "visit.checked_out": "let a visitor out",
  "visitor.contact_verified": "confirmed a visitor’s contact details",
  "visitor.details_deleted": "deleted the details of a visitor",
  "visitor.photo_changed": "took a photograph of a visitor",
  "visitor.restriction_lifted": "lifted a restriction",
  "visitor.document.viewed": "opened an identity document",
  "visitor.document.deleted": "deleted an identity document",
  "visitor.document.uploaded": "added an identity document",
};

const words = (name: string) => name.replaceAll(/[._]/g, " ");

/** What somebody did, to go after their name. An action that is new here still reads well. */
export function sentence(action: string): string {
  const known = sentences[action];
  if (known) return known;
  const parts = action.split(".");
  const did = words(parts.pop()!);
  const what = words(parts.join("."));
  return what ? `${did} ${/^[aeiou]/.test(what) ? "an" : "a"} ${what}` : did;
}

const show = (value: unknown): string => {
  if (value === null || value === "") return "nothing";
  if (typeof value === "boolean") return value ? "yes" : "no";
  if (Array.isArray(value)) return value.length === 0 ? "none" : value.map(show).join(", ");
  if (typeof value === "object") {
    return Object.entries(value)
      .map(([name, one]) => `${words(name)}: ${show(one)}`)
      .join("; ");
  }
  return String(value);
};

const record = (value: unknown): Record<string, unknown> =>
  value === null || value === undefined
    ? {}
    : typeof value === "object" && !Array.isArray(value)
      ? (value as Record<string, unknown>)
      : { value };

/** The fields that differ between the two states. */
export function details(before: unknown, after: unknown) {
  const [old, now] = [record(before), record(after)];
  return [...new Set([...Object.keys(old), ...Object.keys(now)])]
    .map((name) => ({
      name: words(name),
      before: name in old ? show(old[name]) : undefined,
      after: name in now ? show(now[name]) : undefined,
    }))
    .filter((change) => change.before !== change.after);
}
