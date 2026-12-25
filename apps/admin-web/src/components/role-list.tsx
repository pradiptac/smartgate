"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  Checkbox,
  Dialog,
  Field,
  Problem,
  useAction,
  useCan,
  useForm,
  useMe,
} from "@gatepass/web-ui";

type Role = Schemas["Role"];
type Permission = { key: string; description: string };

/** Permissions by what they are about, in the words before the first dot. */
const areas: [string, string[]][] = [
  ["Visitors", ["visitor"]],
  ["Visits", ["booking"]],
  ["Passes", ["pass"]],
  ["Gates", ["gate", "device", "emergency"]],
  ["People and access", ["employee", "user", "role"]],
  ["Organization", ["organization", "tenant", "settings", "billing"]],
  ["Records", ["report", "audit"]],
];

const byArea = (permissions: Permission[]) => {
  const area = (key: string) => key.split(".")[0]!;
  const known = areas.flatMap(([, words]) => words);
  return [
    ...areas.map(([name, words]) => ({
      name,
      permissions: permissions.filter(({ key }) => words.includes(area(key))),
    })),
    { name: "Other", permissions: permissions.filter(({ key }) => !known.includes(area(key))) },
  ].filter((group) => group.permissions.length > 0);
};

/** The roles that people can have. The built-in ones cannot be changed. */
export function Roles() {
  const { session } = useSession();
  const canManage = useCan()("role.manage");
  const [open, setOpen] = useState<{ role?: Role }>();
  const roles = useQuery({
    queryKey: ["roles"],
    queryFn: () => unwrap(session.api.GET("/admin/roles")),
  });
  const permissions = useQuery({
    queryKey: ["permissions"],
    queryFn: () => unwrap(session.api.GET("/admin/permissions")),
  });
  const close = () => setOpen(undefined);
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-4xl">Roles</h1>
        {canManage && permissions.data && <Button onClick={() => setOpen({})}>Add role</Button>}
      </div>
      <p className="mt-3 max-w-prose text-muted">
        A role says what somebody may do. To give one to a person, and to choose where it applies,
        open them under Employees.
      </p>
      <div className="mt-6">
        <Problem error={roles.error ?? permissions.error} />
        {roles.isPending && <p className="text-muted">Loading roles</p>}
      </div>
      {roles.data && (
        <ul className="mt-2 divide-y divide-line border-y border-line bg-card">
          {roles.data.items.map((role) => (
            <li key={role.id} className="px-4 py-4">
              <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2">
                <div className="min-w-0 flex-1 basis-72">
                  <h2 className="text-lg">{role.name}</h2>
                  <p className="text-muted">{role.description}</p>
                </div>
                <p className="text-sm sm:text-right">
                  {role.user_count === 0
                    ? "Nobody has it"
                    : `${role.user_count} ${role.user_count === 1 ? "person has" : "people have"} it`}
                  <span className="block text-muted">
                    {role.is_system ? "Built in" : "Made by your organization"}
                    {role.requires_mfa && ", needs two-step verification"}
                  </span>
                </p>
                {!role.is_system && canManage && permissions.data && (
                  <Button look="quiet" onClick={() => setOpen({ role })}>
                    Edit<span className="sr-only"> {role.name}</span>
                  </Button>
                )}
              </div>
              {permissions.data && (
                <details className="mt-1">
                  <summary className="w-fit cursor-pointer py-2 text-green underline underline-offset-4">
                    What it allows<span className="sr-only">: {role.name}</span>
                  </summary>
                  <dl className="grid gap-x-8 gap-y-4 pt-2 sm:grid-cols-2">
                    {byArea(
                      permissions.data.items.filter(({ key }) => role.permissions.includes(key)),
                    ).map((group) => (
                      <div key={group.name}>
                        <dt className="font-semibold">{group.name}</dt>
                        {group.permissions.map(({ key, description }) => (
                          <dd key={key} className="text-sm">
                            {description}
                          </dd>
                        ))}
                      </div>
                    ))}
                  </dl>
                </details>
              )}
            </li>
          ))}
        </ul>
      )}
      {open && permissions.data && (
        <Dialog wide title={open.role ? `Edit ${open.role.name}` : "Add a role"} onClose={close}>
          <RoleForm role={open.role} permissions={permissions.data.items} onDone={close} />
        </Dialog>
      )}
    </>
  );
}

function RoleForm({
  role,
  permissions,
  onDone,
}: {
  role?: Role;
  permissions: Permission[];
  onDone: () => void;
}) {
  const { session } = useSession();
  const queries = useQueryClient();
  const me = useMe();
  const [chosen, setChosen] = useState(() => new Set(role?.permissions));
  const [deleting, setDeleting] = useState(false);
  const params = { path: { id: role?.id ?? "" } };
  const done = async () => {
    await queries.invalidateQueries({ queryKey: ["roles"] });
    onDone();
  };
  const form = useForm(async (values) => {
    const body = {
      name: values.name ?? "",
      description: values.description ?? "",
      requires_mfa: values.requires_mfa === "on",
      permissions: [...chosen],
    };
    await unwrap(
      role
        ? session.api.PUT("/admin/roles/{id}", { params, body })
        : session.api.POST("/admin/roles", { body }),
    );
    await done();
  });
  const remove = useAction(async () => {
    await unwrap(session.api.DELETE("/admin/roles/{id}", { params }));
    await done();
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  // Nobody can hand out what they do not have. The server checks this too.
  const offered = permissions.filter(
    ({ key }) => chosen.has(key) || me.data?.permissions.includes(key),
  );
  return (
    <form noValidate onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error ?? remove.error} />
      <Field
        label="Name"
        name="name"
        defaultValue={role?.name}
        maxLength={80}
        autoComplete="off"
        problem={problems.name}
      />
      <Field
        label="What is it for? (optional)"
        name="description"
        defaultValue={role?.description}
        maxLength={500}
        autoComplete="off"
        problem={problems.description}
      />
      <Checkbox
        label="People with this role need two-step verification"
        name="requires_mfa"
        defaultChecked={role?.requires_mfa}
      />
      {problems.permissions && <p className="text-danger">{problems.permissions}</p>}
      <div className="grid gap-x-8 gap-y-6 sm:grid-cols-2">
        {byArea(offered).map((group) => (
          <fieldset key={group.name}>
            <legend className="font-semibold">{group.name}</legend>
            {group.permissions.map(({ key, description }) => (
              <Checkbox
                key={key}
                label={description}
                checked={chosen.has(key)}
                onChange={(event) => {
                  const next = new Set(chosen);
                  if (event.target.checked) next.add(key);
                  else next.delete(key);
                  setChosen(next);
                }}
              />
            ))}
          </fieldset>
        ))}
      </div>
      {role && role.user_count > 0 && (
        <p className="text-sm text-muted">
          It changes at once for the {role.user_count === 1 ? "person" : "people"} who{" "}
          {role.user_count === 1 ? "has" : "have"} this role.
        </p>
      )}
      <div className="flex flex-wrap gap-3">
        <Button type="submit" busy={form.busy}>
          {role ? "Save changes" : "Add role"}
        </Button>
        {role && role.user_count === 0 && (
          <Button
            look="quiet"
            busy={remove.busy}
            onClick={() => (deleting ? void remove.run() : setDeleting(true))}
          >
            {deleting ? "Yes, delete this role" : "Delete role"}
          </Button>
        )}
      </div>
    </form>
  );
}
