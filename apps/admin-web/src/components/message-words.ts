import type { Schemas } from "@gatepass/api-client";

type Message = Schemas["Message"];

/** The messages, by the key that their wording has. */
export const messageNames: Record<string, string> = {
  "visitor.received": "Request received",
  "visitor.invited": "Invitation",
  "visitor.approved": "Visit approved",
  "visitor.moved": "Visit moved",
  "visitor.rejected": "Visit declined",
  "visitor.expired": "Nobody answered",
  "visitor.cancelled": "Visit cancelled",
  "visitor.document_rejected": "Document not accepted",
  "visitor.reminder": "Reminder",
  "visitor.pass_replaced": "New pass",
  "visitor.pass_withdrawn": "Pass withdrawn",
  "host.request": "Visit request",
  "host.waiting": "Request still waits",
  "host.cancelled": "Visit cancelled",
  "host.arrived": "Visitor has arrived",
  "host.left": "Visitor has left",
  "host.late": "Visitor has not left",
};

const others: Record<string, string> = {
  "contact.challenge": "Verification code",
  "auth.password_link": "Password link",
  "booking.identity_rejected": "Document not accepted, to the visitor",
  "pass.tell_visitor": "Changed pass, to the visitor",
  "visit.late": "Visitor has not left, to employees",
  "emergency.tell": "Emergency alert",
  "emergency.push": "Emergency alert, on a phone",
  "notification.push": "Alert on a phone",
};

export function nameOf({ type, about }: Pick<Message, "type" | "about">): string {
  const visitor = type === "booking.tell_visitor" && messageNames[`visitor.${about}`];
  if (visitor) return `${visitor}, to the visitor`;
  const host = type === "booking.tell_host" && messageNames[`host.${about}`];
  if (host) return `${host}, to an employee`;
  if (type.startsWith("emergency.") && about === "all_clear") return "All clear";
  return others[type] ?? type.replaceAll(/[._]/g, " ");
}

export const stateNames: Record<Message["state"], string> = {
  failed: "Not sent",
  retrying: "Trying again",
  planned: "Planned",
  sent: "Sent",
  dropped: "No longer needed",
};

const channels: Record<Message["channels"][number], string> = {
  email: "email",
  sms: "text message",
  whatsapp: "WhatsApp",
  push: "phone alert",
};

const problems: Record<NonNullable<Message["problem"]>, string> = {
  no_provider: "GatePass has no provider for this kind of message",
  refused: "The address was refused",
  expired: "It was too late to send it",
  failed: "The provider could not be reached or had a problem",
};

/** How a message went, or why it did not. */
export function outcome(message: Message): string {
  const by = message.channels.map((channel) => channels[channel]).join(" and ");
  return [
    by && `By ${by}`,
    message.problem && problems[message.problem],
    message.attempts > 1 && `${message.attempts} attempts`,
  ]
    .filter(Boolean)
    .join(". ");
}

/** What a visit could look like, to show a text as people get it. */
const example: Record<string, string> = {
  organization: "Demo Works",
  location: "Main office",
  host: "Asha Menon",
  visitor: "Meera Nair",
  party: "Meera Nair of Acme and 1 more",
  person: "Vikram Rao",
  time: "Mon 4 Jan 2027, 10:00 to 11:00",
};

export const filled = (text: string) =>
  text.replaceAll(/\{(\w+)\}/g, (all, name: string) => example[name] ?? all);
