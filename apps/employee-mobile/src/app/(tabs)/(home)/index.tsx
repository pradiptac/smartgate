import { router } from "expo-router";

import {
  Button,
  Note,
  Problem,
  reason,
  Row,
  Rows,
  Screen,
  Section,
  StateLabel,
  useMe,
} from "@gatepass/mobile-ui";
import { dayAt, timeAt, visitorNames, visitTime } from "@gatepass/visits";

import { AlertsOffer } from "@/components/alerts";
import { InsideRow } from "@/components/inside-row";
import { openVisit } from "@/links";
import { useAgenda, useInside, usePending, useVisitsChanged } from "@/visits";

const shown = 3;

export default function Home() {
  const me = useMe();
  const pending = usePending();
  const inside = useInside();
  const upcoming = useAgenda("upcoming");
  const reload = useVisitsChanged();
  const next = upcoming.visits.slice(0, shown);
  const problem = pending.error ?? inside.error ?? upcoming.error;
  if (me.data && !me.data.employee_id) {
    return (
      <Screen>
        <Note>
          Your account does not belong to an employee, so nobody can visit you. Ask an administrator
          to connect it.
        </Note>
      </Screen>
    );
  }
  return (
    <Screen refresh={reload}>
      <Problem message={reason(problem)} />
      {pending.visits.length > 0 && (
        <Section title={pending.count === "1" ? "1 request" : `${pending.count} requests`}>
          <Rows>
            {pending.visits.slice(0, shown).map((visit) => (
              <Row
                key={visit.id}
                title={visitorNames(visit)}
                detail={visitTime(
                  visit.scheduled_start,
                  visit.scheduled_end,
                  visit.location.timezone,
                )}
                onPress={() => openVisit(visit.id)}
              >
                <StateLabel tone="waiting">Needs your answer</StateLabel>
              </Row>
            ))}
          </Rows>
          {(pending.visits.length > shown || pending.hasNextPage) && (
            <Button look="quiet" label="All requests" onPress={() => router.push("/requests")} />
          )}
        </Section>
      )}
      <AlertsOffer />
      <Section title="Inside now">
        {inside.data?.items.length ? (
          <Rows>
            {inside.data.items.map((visitor) => (
              <InsideRow key={visitor.visit_id} visitor={visitor} />
            ))}
          </Rows>
        ) : (
          <Note>{inside.isPending ? "Loading" : "None of your visitors is inside."}</Note>
        )}
      </Section>
      <Section title="Coming up">
        {next.length > 0 ? (
          <Rows>
            {next.map((visit) => (
              <Row
                key={visit.id}
                title={visitorNames(visit)}
                detail={`${dayAt(visit.scheduled_start, visit.location.timezone)}, ${timeAt(visit.scheduled_start, visit.location.timezone)}, ${visit.location.name}`}
                onPress={() => openVisit(visit.id)}
              />
            ))}
          </Rows>
        ) : (
          <Note>{upcoming.isPending ? "Loading" : "No approved visits ahead."}</Note>
        )}
      </Section>
      <Button label="Invite a visitor" onPress={() => router.push("/invite")} />
    </Screen>
  );
}
