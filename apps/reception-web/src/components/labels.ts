import type { Schemas } from "@gatepass/api-client";

export const day = (time: string) =>
  new Date(time).toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" });

export const documentNames: Record<Schemas["DocumentType"], string> = {
  driving_licence: "Driving licence",
  passport: "Passport",
  voter_id: "Voter ID",
  pan: "PAN card",
  aadhaar_masked: "Aadhaar, masked",
  company_id: "Company ID",
  other: "Other document",
};
