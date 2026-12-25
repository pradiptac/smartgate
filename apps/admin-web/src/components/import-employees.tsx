"use client";

import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, Checkbox, Field, Problem, useAction } from "@gatepass/web-ui";

import { Page } from "./employee";

type Report = Schemas["ImportReport"];

/** Checks a file as soon as it is chosen, and adds the people once nothing is wrong. */
export function ImportEmployees() {
  const { session } = useSession();
  const queries = useQueryClient();
  const [file, setFile] = useState<File>();
  const [invite, setInvite] = useState(true);
  const [report, setReport] = useState<Report>();
  const send = useAction(async (chosen: File, options: { check: boolean; invite: boolean }) => {
    setReport(undefined);
    const call = session.api.POST("/admin/employees/import", {
      params: { query: options },
      headers: { "Content-Type": "text/csv" },
      // The file goes as it is, so that the server can tell when its encoding is wrong.
      body: chosen as unknown as string,
      bodySerializer: (body) => body,
    });
    setReport(await unwrap(call));
    if (!options.check) await queries.invalidateQueries({ queryKey: ["employees"] });
  });
  const problem = send.error instanceof ApiError ? send.error.fields.file : undefined;

  if (report?.saved) {
    return (
      <Page title={`Added ${people(report.rows)}`}>
        <p role="status">
          {invite
            ? "Their invitations are on the way. Each link works for 7 days."
            : "They can be found by visitors now. Invite them when they should use GatePass."}
        </p>
        <Link href="/employees" className="mt-4 inline-block text-green underline">
          See the employees
        </Link>
      </Page>
    );
  }
  return (
    <Page title="Import employees">
      <div className="grid max-w-2xl gap-6">
        <div>
          <p>
            Save your list as “CSV UTF-8”, with up to 1,000 people. The first line names the
            columns. Only full_name is required.
          </p>
          <p className="mt-2 text-muted">
            Give company, department and locations by name or code, as they are in Organization. Put
            semicolons between several locations, the main one first.
          </p>
          <a
            href="/employees-example.csv"
            download
            className="mt-2 inline-flex min-h-11 items-center text-green underline"
          >
            Download an example
          </a>
        </div>
        <Problem error={send.error} />
        <Field
          label="File"
          type="file"
          accept=".csv,text/csv"
          problem={problem}
          // Lets the same file be chosen again after it was corrected.
          onClick={(event) => (event.currentTarget.value = "")}
          onChange={(event) => {
            const chosen = event.target.files?.[0];
            if (!chosen) return;
            setFile(chosen);
            void send.run(chosen, { check: true, invite });
          }}
        />
        <Checkbox
          label="Invite everyone in the file"
          hint="Each person gets a link to set a password."
          checked={invite}
          onChange={(event) => {
            setInvite(event.target.checked);
            if (file) void send.run(file, { check: true, invite: event.target.checked });
          }}
        />
      </div>
      <div className="mt-8">
        <p role="status">
          {send.busy && file && `Reading ${file.name}`}
          {report && file && summary(report, file.name)}
        </p>
        {report && report.problems.length > 0 && <Problems report={report} />}
        {report && file && report.problems.length === 0 && (
          <div className="mt-4">
            <Button busy={send.busy} onClick={() => void send.run(file, { check: false, invite })}>
              Add {people(report.rows)}
            </Button>
          </div>
        )}
      </div>
    </Page>
  );
}

const people = (count: number) => (count === 1 ? "1 person" : `${count} people`);

function summary({ rows, problems }: Report, name: string) {
  if (problems.length === 0) return `${name} is ready, with ${people(rows)}.`;
  const count = problems.length === 1 ? "1 thing" : `${problems.length} things`;
  return `${name} has ${count} to correct. Nobody was added. Correct the file and choose it again.`;
}

function Problems({ report }: { report: Report }) {
  return (
    <table className="mt-4 w-full border-collapse border-y border-line bg-card text-left">
      <thead>
        <tr className="border-b border-line">
          <th scope="col" className="px-4 py-2.5">
            Line
          </th>
          <th scope="col" className="px-4 py-2.5">
            Column
          </th>
          <th scope="col" className="px-4 py-2.5">
            What to correct
          </th>
        </tr>
      </thead>
      <tbody>
        {report.problems.map((p) => (
          <tr key={`${p.row} ${p.column}`} className="border-b border-line align-top last:border-0">
            <td className="px-4 py-2.5 tabular-nums">{p.row}</td>
            <td className="px-4 py-2.5">{p.column}</td>
            <td className="px-4 py-2.5">{p.message}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
