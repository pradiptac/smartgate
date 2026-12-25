"use client";

import { useState, type ReactNode } from "react";

import { Button, Problem, useCan } from "@gatepass/web-ui";

import { UnitDialog, type Draft } from "./unit-dialog";
import { useUnits, type Building, type Location, type Units } from "./units";
import { BookingRules } from "./booking-rules";
import { VisitorRules } from "./visitor-rules";

type Edit = (draft: Draft) => void;

export function Organization() {
  const units = useUnits();
  const can = useCan();
  const canManage = can("organization.manage");
  const [draft, setDraft] = useState<Draft | null>(null);
  const edit = canManage ? setDraft : undefined;
  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-4xl">Organization</h1>
          <p className="mt-2 max-w-prose text-muted">
            Visitors choose a location when they book. Departments tell them who they are meeting.
          </p>
        </div>
        {edit && <Button onClick={() => edit({ kind: "company" })}>Add company</Button>}
      </div>
      <div className="mt-6">
        <Problem error={units.error} />
        {units.isPending && <p className="text-muted">Loading the organization</p>}
      </div>
      {units.data?.companies.map((company) => (
        <section key={company.id} aria-labelledby={company.id} className="mt-10">
          <Row
            unit={company}
            onEdit={edit && (() => edit({ kind: "company", unit: company }))}
            className="border-b-4 border-strap pb-3"
          >
            <h2 id={company.id} className="text-2xl">
              {company.name}
            </h2>
            {company.legal_name && <p className="text-muted">{company.legal_name}</p>}
          </Row>
          <div className="mt-5 grid gap-x-10 gap-y-8 md:grid-cols-[3fr_2fr]">
            <Locations units={units.data} companyId={company.id} edit={edit} />
            <Departments units={units.data} companyId={company.id} edit={edit} />
          </div>
        </section>
      ))}
      {can("settings.manage") && (
        <>
          <BookingRules />
          <VisitorRules />
        </>
      )}
      {draft && <UnitDialog draft={draft} onClose={() => setDraft(null)} />}
    </>
  );
}

function Locations({ units, companyId, edit }: { units: Units; companyId: string; edit?: Edit }) {
  const locations = units.locations.filter((l) => l.company_id === companyId);
  return (
    <div>
      <Heading
        title="Locations"
        onAdd={edit && (() => edit({ kind: "location", parentId: companyId }))}
        addLabel="Add location"
      />
      {locations.length === 0 && <p className="mt-3 text-muted">No locations yet.</p>}
      <ul className="mt-3 grid gap-4">
        {locations.map((location) => (
          <li key={location.id} className="rounded-lg border border-line bg-card p-4">
            <LocationCard units={units} location={location} edit={edit} />
          </li>
        ))}
      </ul>
    </div>
  );
}

function LocationCard({
  units,
  location,
  edit,
}: {
  units: Units;
  location: Location;
  edit?: Edit;
}) {
  const buildings = units.buildings.filter((b) => b.location_id === location.id);
  const place = [location.address?.line1, location.address?.city].filter(Boolean).join(", ");
  return (
    <>
      <Row
        unit={location}
        onEdit={
          edit && (() => edit({ kind: "location", parentId: location.company_id, unit: location }))
        }
      >
        <h4 className="font-semibold">
          {location.name}
          {location.code && <span className="font-normal text-muted"> ({location.code})</span>}
        </h4>
        <p className="text-sm text-muted">{place || location.timezone}</p>
      </Row>
      {buildings.map((building) => (
        <Directory key={building.id} units={units} building={building} edit={edit} />
      ))}
      {edit && (
        <Quiet
          label="Add building"
          of={location.name}
          onClick={() => edit({ kind: "building", parentId: location.id })}
        />
      )}
    </>
  );
}

/** A building and its floors, highest first, like the board in its lobby. */
function Directory({ units, building, edit }: { units: Units; building: Building; edit?: Edit }) {
  const floors = units.floors.filter((f) => f.building_id === building.id).toReversed();
  return (
    <div className="mt-4 border-t border-line pt-3">
      <Row
        unit={building}
        onEdit={
          edit && (() => edit({ kind: "building", parentId: building.location_id, unit: building }))
        }
      >
        <h5 className="font-semibold">{building.name}</h5>
      </Row>
      <ul>
        {floors.map((floor) => (
          <li key={floor.id} className="flex items-center gap-3">
            <span
              aria-label={`Level ${floor.level}`}
              role="img"
              className="w-9 shrink-0 rounded-sm bg-green py-0.5 text-center font-semibold text-card tabular-nums"
            >
              {floor.level}
            </span>
            <Row
              unit={floor}
              onEdit={edit && (() => edit({ kind: "floor", parentId: building.id, unit: floor }))}
              className="grow"
            >
              {floor.name}
            </Row>
          </li>
        ))}
      </ul>
      {edit && (
        <Quiet
          label="Add floor"
          of={building.name}
          onClick={() => edit({ kind: "floor", parentId: building.id })}
        />
      )}
    </div>
  );
}

function Departments({ units, companyId, edit }: { units: Units; companyId: string; edit?: Edit }) {
  const departments = units.departments.filter((d) => d.company_id === companyId);
  return (
    <div>
      <Heading
        title="Departments"
        onAdd={edit && (() => edit({ kind: "department", parentId: companyId }))}
        addLabel="Add department"
      />
      {departments.length === 0 && <p className="mt-3 text-muted">No departments yet.</p>}
      <ul className="mt-3 divide-y divide-line">
        {departments.map((department) => (
          <li key={department.id}>
            <Row
              unit={department}
              onEdit={
                edit && (() => edit({ kind: "department", parentId: companyId, unit: department }))
              }
            >
              {department.name}
              {department.code && <span className="text-muted"> ({department.code})</span>}
            </Row>
          </li>
        ))}
      </ul>
    </div>
  );
}

function Heading({
  title,
  onAdd,
  addLabel,
}: {
  title: string;
  onAdd?: () => void;
  addLabel: string;
}) {
  return (
    <div className="flex min-h-11 items-center justify-between gap-3">
      <h3 className="text-lg font-semibold">{title}</h3>
      {onAdd && <Quiet label={addLabel} onClick={onAdd} />}
    </div>
  );
}

function Row({
  unit,
  onEdit,
  className = "",
  children,
}: {
  unit: { name: string; status: string };
  onEdit?: () => void;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div className={`flex min-h-11 items-center justify-between gap-3 ${className}`}>
      <div className={unit.status === "active" ? "" : "text-muted"}>
        {children}
        {unit.status !== "active" && <p className="text-sm">Inactive</p>}
      </div>
      {onEdit && <Quiet label="Edit" of={unit.name} onClick={onEdit} />}
    </div>
  );
}

function Quiet({ label, of, onClick }: { label: string; of?: string; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      // Says which one a repeated button belongs to.
      aria-label={of && `${label}: ${of}`}
      className="min-h-11 shrink-0 text-green underline underline-offset-4 hover:text-green-dark"
    >
      {label}
    </button>
  );
}
