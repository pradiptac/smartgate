import { PassCard } from "@gatepass/web-ui";

export default function Home() {
  return (
    <PassCard issuer="GatePass" title="Open the link you were sent">
      <p>
        Each organization has its own visitor page. Use the link in your invitation, or ask the
        person you are visiting for it.
      </p>
    </PassCard>
  );
}
