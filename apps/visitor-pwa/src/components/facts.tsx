import { MapPin, type LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

import type { Schemas } from "@gatepass/api-client";
import { useWords } from "@gatepass/language/react";

export const Facts = ({ children }: { children: ReactNode }) => (
  <dl className="mt-6 grid gap-4">{children}</dl>
);

export function Fact({
  name,
  icon: Icon,
  children,
}: {
  name: string;
  icon: LucideIcon;
  children: ReactNode;
}) {
  return (
    <div className="relative min-h-10 pl-14">
      <dt className="text-sm text-muted">
        <span className="absolute top-0.5 left-0 flex size-10 items-center justify-center rounded-lg bg-green-soft text-green">
          <Icon aria-hidden className="size-5" />
        </span>
        {name}
      </dt>
      <dd className="break-words">{children}</dd>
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
    <Fact name={t("Place")} icon={MapPin}>
      {name}
      {lines.map((line) => (
        <span key={line} className="block text-muted">
          {line}
        </span>
      ))}
    </Fact>
  );
}
