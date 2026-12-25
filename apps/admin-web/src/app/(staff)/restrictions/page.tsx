import type { Metadata } from "next";

import { Restrictions } from "@gatepass/web-ui";

export const metadata: Metadata = { title: "Restrictions, GatePass administration" };

export default function Page() {
  return (
    <>
      <h1 className="text-4xl">Restrictions</h1>
      <p className="mt-3 max-w-xl">
        People who may not come in, or about whom the gate has to call a supervisor first. It counts
        at every location. To restrict a visitor you know, open them at the reception desk.
      </p>
      <Restrictions />
    </>
  );
}
