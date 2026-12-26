import type { ReactNode } from "react";

import type { Schemas } from "@gatepass/api-client";
import { useWords } from "@gatepass/language/react";

export const Facts = ({ children }: { children: ReactNode }) => (
  <dl className="mt-6 grid gap-4">{children}</dl>
);

export function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-sm text-muted">{name}</dt>
      <dd>{children}</dd>
    </div>
  );
}

export function Place({ name, address }: { name: string; address: Schemas["Address"] }) {
  const { t } = useWords();
  const lines = address
    ? [
        address.line1,
        address.line2,
        [address.city, address.postal_code].filter(Boolean).join(" "),
        address.state,
      ].filter(Boolean)
    : [];
  return (
    <Fact name={t("Place")}>
      {name}
      {lines.map((line) => (
        <span key={line} className="block text-muted">
          {line}
        </span>
      ))}
    </Fact>
  );
}
