"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound } from "lucide-react";
import { useState } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Checkbox,
  Problem,
  Select,
  useAction,
  useMe,
  SectionTitle,
} from "@gatepass/web-ui";

import type { Units } from "./units";

type Scope = Schemas["Scope"];
interface Assignment {
  role_id: string;
  tenant_wide: boolean;
  scopes: Scope[];
}

/** What a person may do, and where. */
export function Roles({ userId, units }: { userId: string; units: Units }) {
  const { session } = useSession();
  const me = useMe();
  const user = useQuery({
    queryKey: ["user", userId],
    queryFn: () =>
      unwrap(session.api.GET("/admin/users/{id}", { params: { path: { id: userId } } })),
  });
  const roles = useQuery({
    queryKey: ["roles"],
    queryFn: () => unwrap(session.api.GET("/admin/roles")),
  });
  return (
    <section aria-labelledby="roles" className="panel">
      <SectionTitle id="roles" icon={KeyRound}>
        Roles
      </SectionTitle>
      <div className="mt-3">
        <Problem error={user.error ?? roles.error} />
        {me.data?.id === userId ? (
          <p className="text-muted">Ask another administrator to change your own roles.</p>
        ) : (
          user.data &&
          roles.data && (
            <RoleForm
              // Starts again from what is stored after each save.
              key={user.dataUpdatedAt}
              userId={userId}
              units={units}
              roles={roles.data.items}
              stored={user.data.roles}
            />
          )
        )}
      </div>
    </section>
  );
}

function RoleForm({
  userId,
  units,
  roles,
  stored,
}: {
  userId: string;
  units: Units;
  roles: Schemas["Role"][];
  stored: Assignment[];
}) {
  const { session } = useSession();
  const queries = useQueryClient();
  const [assigned, setAssigned] = useState(
    () =>
      new Map(
        stored.map(({ role_id, tenant_wide, scopes }) => [
          role_id,
          { role_id, tenant_wide, scopes },
        ]),
      ),
  );
  const set = (id: string, assignment: Assignment | undefined) =>
    setAssigned((before) => {
      const next = new Map(before);
      if (assignment) next.set(id, assignment);
      else next.delete(id);
      return next;
    });
  const nowhere = [...assigned.values()].some((a) => !a.tenant_wide && a.scopes.length === 0);
  const save = useAction(async () => {
    const body = { roles: [...assigned.values()] };
    await unwrap(
      session.api.PUT("/admin/users/{id}/roles", { params: { path: { id: userId } }, body }),
    );
    await queries.invalidateQueries({ queryKey: ["user", userId] });
  });
  return (
    <div className="grid gap-1">
      <p className="text-sm text-muted">Saving signs this person out, so that it takes effect.</p>
      <Problem error={save.error} />
      {roles.map((role) => {
        const assignment = assigned.get(role.id);
        return (
          <div key={role.id}>
            <Checkbox
              label={role.name}
              hint={role.description}
              checked={!!assignment}
              onChange={(event) =>
                set(
                  role.id,
                  event.target.checked
                    ? { role_id: role.id, tenant_wide: true, scopes: [] }
                    : undefined,
                )
              }
            />
            {/* The Employee role covers a person's own visitors, wherever they are. */}
            {assignment && !(role.key === "employee" && assignment.tenant_wide) && (
              <div className="mb-4 ml-9 grid gap-2">
                <Select
                  label={`Where ${role.name} applies`}
                  value={assignment.tenant_wide ? "all" : "some"}
                  onChange={(event) =>
                    set(role.id, {
                      ...assignment,
                      tenant_wide: event.target.value === "all",
                      scopes: [],
                    })
                  }
                >
                  <option value="all">The whole organization</option>
                  <option value="some">Only some places</option>
                </Select>
                {!assignment.tenant_wide && (
                  <Places
                    units={units}
                    scopes={assignment.scopes}
                    onChange={(scopes) => set(role.id, { ...assignment, scopes })}
                  />
                )}
              </div>
            )}
          </div>
        );
      })}
      {nowhere && <p className="text-sm text-muted">Choose at least one place for each role.</p>}
      <div className="mt-3">
        <Button look="quiet" busy={save.busy || nowhere} onClick={() => void save.run()}>
          Save roles
        </Button>
      </div>
    </div>
  );
}

function Places({
  units,
  scopes,
  onChange,
}: {
  units: Units;
  scopes: Scope[];
  onChange: (scopes: Scope[]) => void;
}) {
  const known = [
    ...units.companies.map((c) => ({
      type: "company" as const,
      id: c.id,
      name: c.name,
      note: "Company",
    })),
    ...units.locations.map((l) => ({
      type: "location" as const,
      id: l.id,
      name: l.name,
      note: "Location",
    })),
    ...units.departments.map((d) => ({
      type: "department" as const,
      id: d.id,
      name: d.name,
      note: "Department",
    })),
    ...units.gates.map((g) => ({
      type: "gate" as const,
      id: g.id,
      name: g.name,
      note: `Gate at ${units.locations.find((l) => l.id === g.location_id)?.name ?? "a location"}`,
    })),
  ];
  // Keep what this person may not see, so that saving does not take it away unseen.
  const others = scopes
    .filter((scope) => !known.some((place) => place.id === scope.id))
    .map((scope) => ({ ...scope, name: `One ${scope.type}`, note: undefined }));
  return (
    <div>
      {[...known, ...others].map(({ type, id, name, note }) => (
        <Checkbox
          key={id}
          label={name}
          hint={note}
          checked={scopes.some((scope) => scope.id === id)}
          onChange={(event) =>
            onChange(
              event.target.checked
                ? [...scopes, { type, id }]
                : scopes.filter((scope) => scope.id !== id),
            )
          }
        />
      ))}
    </div>
  );
}
