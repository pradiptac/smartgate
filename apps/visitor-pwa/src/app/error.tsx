"use client";

import { Button, PassCard } from "@gatepass/web-ui";

export default function ErrorPage({ reset }: { reset: () => void }) {
  return (
    <PassCard issuer="GatePass" title="This page didn't load">
      <p>The connection may have dropped.</p>
      <div className="mt-6 grid">
        <Button onClick={reset}>Try again</Button>
      </div>
    </PassCard>
  );
}
