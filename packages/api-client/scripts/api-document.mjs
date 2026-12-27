// Writes API.md from the API contract and from the errors in the backend. Run it with `pnpm generate`.
import { globSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { load } from "js-yaml";

const root = join(import.meta.dirname, "../../..");
const contract = load(readFileSync(join(root, "backend/api/openapi.yaml"), "utf8"));

const subjects = {
  auth: "Signing in and sessions",
  visitor: "Visitors, without an account",
  reception: "Reception, visitors and visits",
  organization: "Organization and settings",
  employees: "Employees and their visits",
  access: "Roles, accounts and company sign-in",
  gate: "The gate",
  devices: "Gate devices",
  messages: "Messages",
  reports: "Reports",
  subscription: "Plan and copies of the data",
  audit: "Audit log",
  apps: "Mobile apps",
};

const named = (ref) => ref.split("/").at(-1);
const follow = (one) => (one?.$ref ? follow(ref(one.$ref)) : one);
const ref = (path) =>
  path
    .slice(2)
    .split("/")
    .reduce((at, key) => at[key], contract);
const line = (text = "") =>
  String(text)
    .trim()
    .replaceAll("|", "\\|")
    .replace(/\s*\n\s*/g, " ");
const anchor = (heading) =>
  heading
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s_-]/gu, "")
    .replaceAll(" ", "-");
const table = (head, rows) =>
  rows.length === 0
    ? []
    : [
        `| ${head.join(" | ")} |`,
        `|${" --- |".repeat(head.length)}`,
        ...rows.map((row) => `| ${row.join(" | ")} |`),
        "",
      ];

/** What a value is, in a few words. */
function kind(schema) {
  if (!schema) return "anything";
  if (schema.$ref) return `[${named(schema.$ref)}](#${named(schema.$ref).toLowerCase()})`;
  const empty = schema.nullable ? " or null" : "";
  if (schema.allOf) return schema.allOf.map(kind).join(" and ") + empty;
  if (schema.enum) return schema.enum.map((one) => `\`${one}\``).join(", ") + empty;
  if (schema.type === "array") return `list of ${kind(schema.items)}${empty}`;
  if (schema.type === "object" && typeof schema.additionalProperties === "object")
    return `map to ${kind(schema.additionalProperties)}${empty}`;
  const limits = [
    ["minLength", "at least", "characters"],
    ["maxLength", "up to", "characters"],
    ["minimum", "from", ""],
    ["maximum", "to", ""],
    ["minItems", "at least", "items"],
    ["maxItems", "up to", "items"],
  ]
    .filter(([key]) => schema[key] !== undefined)
    .map(([key, before, after]) => `${before} ${schema[key]} ${after}`.trim());
  return (
    [
      [schema.type ?? "anything", schema.format && `(${schema.format})`].filter(Boolean).join(" "),
      ...limits,
    ].join(", ") + empty
  );
}

/** One row for each field, with those of nested objects below it. */
function fields(schema, before = "") {
  const parts = (schema.allOf ?? [schema]).filter((part) => !part.$ref);
  return parts.flatMap((part) =>
    Object.entries(part.properties ?? {}).flatMap(([name, value]) => {
      const inner = value.type === "array" ? value.items : value;
      const path = `${before}${name}${value.type === "array" ? "[]" : ""}`;
      return [
        [
          `\`${before}${name}\``,
          inner?.properties ? kind({ ...value, items: { type: "object" } }) : kind(value),
          part.required?.includes(name) ? "yes" : "",
          line(
            [value.description, value.example !== undefined && `For example \`${value.example}\`.`]
              .filter(Boolean)
              .join(". ")
              .replace("..", "."),
          ),
        ],
        ...(inner?.properties ? fields(inner, `${path}.`) : []),
      ];
    }),
  );
}

const fieldTable = (schema, need) => table(["Field", "Value", need, "Meaning"], fields(schema));

/** The content of a request or an answer. */
function content(holder, title, need) {
  return Object.entries(holder?.content ?? {}).flatMap(([type, { schema }]) => {
    if (type !== "application/json") return [`${title}: a file, \`${type}\``, ""];
    if (schema.$ref || !fields(schema).length) return [`${title}: ${kind(schema)}`, ""];
    const shared = (schema.allOf ?? []).filter((part) => part.$ref).map(kind);
    return [
      `${title}${shared.length ? `: ${shared.join(" and ")}, and` : ""}`,
      "",
      ...fieldTable(schema, need),
    ];
  });
}

const operations = Object.entries(contract.paths).flatMap(([path, item]) =>
  Object.entries(item)
    .filter(([method]) => ["get", "post", "put", "patch", "delete"].includes(method))
    .map(([method, operation]) => ({
      ...operation,
      name: `${method.toUpperCase()} ${path}`,
      parameters: [...(item.parameters ?? []), ...(operation.parameters ?? [])].map(follow),
    })),
);

function describe(operation) {
  const answers = Object.entries(operation.responses).filter(([status]) => status !== "default");
  return [
    `### \`${operation.name}\``,
    "",
    `${line(operation.summary)}.${operation.security?.length === 0 ? " **No sign-in needed.**" : ""}`,
    "",
    ...(operation.description ? [operation.description.trim(), ""] : []),
    ...table(
      ["Parameter", "In", "Value", "Required", "Meaning"],
      operation.parameters.map((one) => [
        `\`${one.name}\``,
        one.in,
        kind(one.schema),
        one.required ? "yes" : "",
        line(one.description),
      ]),
    ),
    ...content(follow(operation.requestBody), "Send", "Required"),
    ...answers.flatMap(([status, answer]) => {
      const full = follow(answer);
      const title = `Answer \`${status}\`, ${line(full.description).replace(/\.$/, "")}`;
      return full.content ? content(full, title, "Always there") : [title, ""];
    }),
  ];
}

/** Every error in the backend, with its status and texts. */
function errors() {
  const status = {
    BadRequest: 400,
    Unauthorized: 401,
    Forbidden: 403,
    NotFound: 404,
    MethodNotAllowed: 405,
    Conflict: 409,
    RequestEntityTooLarge: 413,
    UnsupportedMediaType: 415,
    UnprocessableEntity: 422,
    UpgradeRequired: 426,
    TooManyRequests: 429,
    InternalServerError: 500,
    BadGateway: 502,
    ServiceUnavailable: 503,
  };
  const found = new Map([
    [
      "INVALID_REQUEST",
      { status: 422, texts: new Set(["Some details need to be corrected. `fields` says which."]) },
    ],
  ]);
  const call =
    /\b(?:New\(http\.Status(\w+),\s*|Conflict\()"([A-Z_]+)",\s*(?:fmt\.Sprintf\()?(?:"((?:[^"\\]|\\.)*)")?/g;
  for (const file of globSync("backend/internal/**/*.go", { cwd: root }).sort()) {
    if (file.endsWith("_test.go")) continue;
    for (const [, name = "Conflict", code, text] of readFileSync(join(root, file), "utf8").matchAll(
      call,
    )) {
      if (code === "SLUG_TAKEN") continue; // Only a command answers this.
      if (!status[name]) throw new Error(`${file}: which number is http.Status${name}?`);
      const one = found.get(code) ?? { status: status[name], texts: new Set() };
      if (text) one.texts.add(line(text.replaceAll('\\"', '"').replace(/%[ds]/g, "…")));
      found.set(code, one);
    }
  }
  return [...found]
    .sort(([a, x], [b, y]) => x.status - y.status || a.localeCompare(b))
    .map(([code, one]) => [
      `\`${code}\``,
      one.status,
      [...one.texts].join("<br>") || "Something still depends on it.",
    ]);
}

const heading = (tag) => {
  if (!subjects[tag]) throw new Error(`Give the tag ${tag} a heading in ${import.meta.filename}.`);
  return subjects[tag];
};
const tags = contract.tags.map(({ name }) => ({
  name,
  heading: heading(name),
  all: operations.filter((one) => one.tags[0] === name),
}));

const missing = operations.filter((one) => !tags.some((tag) => tag.all.includes(one)));
if (missing.length)
  throw new Error(`Without a known tag: ${missing.map((one) => one.name).join(", ")}`);

const document = [
  "# GatePass 360 API",
  "",
  "<!-- Written by `pnpm generate`. Do not change it by hand: change backend/api/openapi.yaml. -->",
  "",
  `${operations.length} operations, version ${contract.info.version}. This page is made from the contract in`,
  "[backend/api/openapi.yaml](backend/api/openapi.yaml), and the tests of the backend compare every answer with that contract.",
  "What the product does is in [FEATURES.md](FEATURES.md).",
  "",
  "GatePass's own apps use this API. **It is not open to other programs yet**: there are no keys for them.",
  "",
  "## How it works",
  "",
  `- Addresses start with \`${contract.servers[0].url}\`. On a developer's computer that is \`http://localhost:8080${contract.servers[0].url}\`.`,
  "- Requests and answers are JSON in UTF-8, except for files. Unknown fields are refused.",
  "- Times are RFC 3339, such as `2026-12-27T09:30:00+05:30`. Identifiers are UUIDs.",
  "- **Signing in:** `POST /auth/login` gives an access token. Send it as `Authorization: Bearer <token>`. It works for a few",
  "  minutes; `POST /auth/refresh` exchanges the refresh token for new ones. Browsers get the refresh token as a cookie that",
  "  scripts cannot read, and send the header `X-GatePass-Client: web` with it.",
  "- **Two-step verification:** while `next` in the answer is not `none`, the token works only for that step and to sign out.",
  "- **Permissions** are in brackets behind the title of an operation, such as `(visitor.read)`. They count at the places that",
  "  the person's roles cover. Something at another place, or in another organization, answers `404`.",
  "- **Lists** come in pages. Send `next_cursor` of one page as `cursor` to get the next. It is null on the last page.",
  "- **Repeating a request** whose answer got lost: send the same `Idempotency-Key` where an operation takes one.",
  "- Mobile apps name themselves in `X-GatePass-App`, such as `security_mobile/1.4.0`. A version that is too old gets `426`.",
  "- Every answer has an `X-Request-Id`. The logs of the server have it too.",
  "",
  "```sh",
  "curl http://localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \\",
  `  -d '{"tenant":"demo","identifier":"reception@demo.example","password":"gatepass-demo-1","client_type":"web"}'`,
  "curl http://localhost:8080/api/v1/reception/dashboard -H 'Authorization: Bearer <access_token>'",
  "```",
  "",
  "## Contents",
  "",
  ...tags.map((tag) => `- [${tag.heading}](#${anchor(tag.heading)}) (${tag.all.length})`),
  "- [Errors](#errors)",
  "- [Shared structures](#shared-structures)",
  "",
  ...tags.flatMap((tag) => [
    `## ${tag.heading}`,
    "",
    ...tag.all.map((one) => `- [\`${one.name}\`](#${anchor(one.name)}) ${line(one.summary)}`),
    "",
    ...tag.all.flatMap(describe),
  ]),
  "## Errors",
  "",
  "An error looks like this. `code` stays the same and is safe to compare; `message` is for people and may change.",
  "",
  "```json",
  JSON.stringify(
    {
      error: {
        code: "INVALID_REQUEST",
        message: "Some details need to be corrected.",
        request_id: "…",
        fields: { name: "This cannot be empty." },
      },
    },
    null,
    2,
  ),
  "```",
  "",
  "A pass that the gate refuses gives `409` with a [ScanReason](#scanreason) as its code.",
  "",
  ...table(["Code", "Status", "What people read"], errors()),
  "## Shared structures",
  "",
  ...Object.entries(contract.components.schemas).flatMap(([name, schema]) => {
    const shared = (schema.allOf ?? []).filter((part) => part.$ref).map(kind);
    const rows = fields(schema);
    return [
      `### ${name}`,
      "",
      ...(schema.description ? [schema.description.trim(), ""] : []),
      ...(shared.length
        ? [`Everything in ${shared.join(" and ")}${rows.length ? ", and" : "."}`, ""]
        : []),
      ...(rows.length
        ? fieldTable(schema, "Always there")
        : shared.length
          ? []
          : [kind(schema), ""]),
    ];
  }),
];

writeFileSync(
  join(root, "API.md"),
  document
    .join("\n")
    .replace(/\n{3,}/g, "\n\n")
    .trimEnd() + "\n",
);
