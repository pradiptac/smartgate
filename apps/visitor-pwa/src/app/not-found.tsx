import { PassCard } from "@gatepass/web-ui";

export default function NotFound() {
  return (
    <PassCard issuer="GatePass" title="No visitor page here">
      <p>
        Check the link for typing mistakes, or ask the person you are visiting to send it again.
      </p>
    </PassCard>
  );
}
