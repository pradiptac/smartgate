"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, Dialog, Field, Problem, Select, useAction, useCan } from "@gatepass/web-ui";

import { day, documentNames } from "./labels";
import { Review } from "./review";

type Document = Schemas["VisitorDocument"];

/** The identity documents of a visitor, with every earlier version. */
export function Documents({ visitor }: { visitor: Schemas["Visitor"] }) {
  const { session } = useSession();
  const queries = useQueryClient();
  const can = useCan();
  const [adding, setAdding] = useState<Document | "new">();
  const [opened, setOpened] = useState<Document>();
  const params = { path: { id: visitor.id } };
  const list = useQuery({
    queryKey: ["documents", visitor.id],
    queryFn: () => unwrap(session.api.GET("/reception/visitors/{id}/documents", { params })),
    // The check takes some seconds.
    refetchInterval: ({ state }) =>
      state.data?.items.some((d) => d.scan_status === "quarantined") ? 2000 : false,
  });
  // An upload that was broken off says nothing about the visitor.
  const documents = list.data?.items.filter((d) => d.scan_status !== "awaiting_upload") ?? [];
  const groups = [...Map.groupBy(documents, (d) => d.group_id).values()];
  const mayUpload = can("visitor.update");
  const refresh = async () => {
    await Promise.all([
      queries.invalidateQueries({ queryKey: ["documents", visitor.id] }),
      queries.invalidateQueries({ queryKey: ["documents-to-review"] }),
    ]);
  };
  return (
    <section aria-labelledby="documents" className="mt-14">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h2 id="documents" className="text-2xl">
          Identity documents
        </h2>
        {mayUpload && (
          <Button look="quiet" onClick={() => setAdding("new")}>
            Add document
          </Button>
        )}
      </div>
      <Problem error={list.error} />
      <p role="status" className="mt-2 text-muted">
        {list.isPending && "Loading documents"}
        {list.isSuccess && groups.length === 0 && "No documents yet."}
      </p>
      {groups.length > 0 && (
        <ul className="mt-3 divide-y divide-line border-y border-line bg-card">
          {groups.map(([newest, ...earlier]) => (
            <li key={newest!.group_id} className="px-4 py-4">
              <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
                <div className="min-w-0 flex-1 basis-64">
                  <p className="font-semibold">{documentNames[newest!.document_type]}</p>
                  <Standing document={newest!} />
                </div>
                <div className="flex flex-wrap gap-3">
                  {mayUpload && newest!.scan_status !== "quarantined" && (
                    <Button look="quiet" onClick={() => setAdding(newest)}>
                      Upload again
                    </Button>
                  )}
                  <Open document={newest!} onOpen={setOpened} />
                </div>
              </div>
              {earlier.length > 0 && (
                <details className="mt-2">
                  <summary className="min-h-11 cursor-pointer py-2.5 text-green">
                    Earlier versions ({earlier.length})
                  </summary>
                  <ul className="grid gap-3 border-l-4 border-line pl-4">
                    {earlier.map((version) => (
                      <li
                        key={version.id}
                        className="flex flex-wrap items-center justify-between gap-3"
                      >
                        <div className="min-w-0 flex-1 basis-64">
                          <p>
                            Version {version.version}
                            {version.uploaded_at && `, ${day(version.uploaded_at)}`}
                          </p>
                          <Standing document={version} />
                        </div>
                        <Open document={version} onOpen={setOpened} />
                      </li>
                    ))}
                  </ul>
                </details>
              )}
            </li>
          ))}
        </ul>
      )}
      {adding && (
        <Dialog
          title={
            adding === "new"
              ? "Add a document"
              : `${documentNames[adding.document_type]}, new version`
          }
          onClose={() => setAdding(undefined)}
        >
          <Upload
            visitorId={visitor.id}
            replaces={adding === "new" ? undefined : adding}
            onDone={async () => {
              await refresh();
              setAdding(undefined);
            }}
          />
        </Dialog>
      )}
      {opened && (
        <Review
          document={{ ...opened, visitor_name: visitor.full_name }}
          onClose={() => setOpened(undefined)}
          onDecided={refresh}
        />
      )}
    </section>
  );
}

function Open({ document, onOpen }: { document: Document; onOpen: (document: Document) => void }) {
  if (document.scan_status !== "clean" || document.deleted_at) return null;
  const toReview = document.review_status === "pending" && !document.replaced;
  return (
    <Button look={toReview ? "primary" : "quiet"} onClick={() => onOpen(document)}>
      {toReview ? "Review" : "Open"}
      <span className="sr-only">
        {" "}
        {documentNames[document.document_type]}, version {document.version}
      </span>
    </Button>
  );
}

/** Where a document stands: its safety check, the last decision and how long it is kept. */
function Standing({ document }: { document: Document }) {
  const last = document.reviews.at(-1);
  const kept =
    document.deleted_at && document.scan_status === "clean"
      ? `File deleted on ${day(document.deleted_at)}`
      : document.retention_until && !document.deleted_at
        ? `Kept until ${day(document.retention_until)}`
        : "";
  return (
    <>
      <p>
        {document.scan_status === "quarantined" && "Checking the file for malware"}
        {document.scan_status === "infected" && (
          <span className="text-danger">Refused and deleted: the file contains malware</span>
        )}
        {document.scan_status === "failed" && (
          <span className="text-danger">
            Refused and deleted: the file is damaged or could not be checked
          </span>
        )}
        {document.scan_status === "clean" && !last && (
          <>{document.replaced ? "Replaced before it was reviewed" : "Waiting for review"}</>
        )}
        {last?.decision === "verified" && (
          <span className="text-green">
            Verified by {last.reviewer_name} on {day(last.created_at)}
          </span>
        )}
        {last?.decision === "rejected" && (
          <span className="text-danger">
            Rejected by {last.reviewer_name} on {day(last.created_at)}: {last.reason}
          </span>
        )}
      </p>
      {kept && <p className="text-sm text-muted">{kept}</p>}
    </>
  );
}

const MAX_BYTES = 10 * 1024 * 1024;
const accepted: Schemas["DocumentMimeType"][] = ["application/pdf", "image/jpeg", "image/png"];
const isAccepted = (type: string): type is Schemas["DocumentMimeType"] =>
  (accepted as string[]).includes(type);

/** Sends a file straight to the storage and reports how much of it has arrived. */
function sendFile(
  { url, method, headers }: Schemas["DocumentUpload"]["upload"],
  file: File,
  onProgress: (share: number) => void,
) {
  // fetch cannot report progress.
  return new Promise<void>((resolve, reject) => {
    const request = new XMLHttpRequest();
    const fail = () =>
      reject(
        new ApiError(
          0,
          "UPLOAD_FAILED",
          "The file didn't arrive. Check your connection and retry.",
        ),
      );
    request.upload.onprogress = (event) => onProgress(event.loaded / event.total);
    request.onload = () => (request.status < 300 ? resolve() : fail());
    request.onerror = request.onabort = fail;
    request.open(method, url);
    for (const [name, value] of Object.entries(headers)) request.setRequestHeader(name, value);
    request.send(file);
  });
}

function Upload({
  visitorId,
  replaces,
  onDone,
}: {
  visitorId: string;
  replaces?: Document;
  onDone: () => Promise<void>;
}) {
  const { session } = useSession();
  const [progress, setProgress] = useState<number>();
  const [problems, setProblems] = useState<{ type?: string; file?: string }>({});
  const upload = useAction(
    async (document_type: Schemas["DocumentType"], mime_type: string, file: File) => {
      setProgress(0);
      try {
        const started = await unwrap(
          session.api.POST("/reception/visitors/{id}/documents", {
            params: { path: { id: visitorId } },
            body: {
              document_type,
              mime_type: mime_type as Schemas["DocumentMimeType"],
              file_size_bytes: file.size,
              ...(replaces && { replaces: replaces.id }),
            },
          }),
        );
        await sendFile(started.upload, file, setProgress);
        await unwrap(
          session.api.POST("/reception/documents/{id}/complete", {
            params: { path: { id: started.id } },
          }),
        );
        await onDone();
      } finally {
        setProgress(undefined);
      }
    },
  );
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const values = new FormData(event.currentTarget);
    const type = replaces?.document_type ?? String(values.get("document_type"));
    const file = values.get("file") as File;
    const found = {
      type: type ? undefined : "Choose a type of document.",
      file: !file.size
        ? "Choose a file."
        : !isAccepted(file.type)
          ? "Choose a PDF, JPEG or PNG file."
          : file.size > MAX_BYTES
            ? "Choose a file of at most 10 MB."
            : undefined,
    };
    setProblems(found);
    if (!found.type && !found.file) {
      void upload.run(type as Schemas["DocumentType"], file.type, file);
    }
  };
  return (
    <form noValidate onSubmit={submit} className="grid gap-5">
      <Problem error={upload.error} />
      {!replaces && (
        <Select
          label="Type of document"
          hint="Hide all but the last four digits of an Aadhaar number before you scan it."
          name="document_type"
          defaultValue=""
          problem={problems.type}
        >
          <option value="">Choose one</option>
          {Object.entries(documentNames).map(([type, name]) => (
            <option key={type} value={type}>
              {name}
            </option>
          ))}
        </Select>
      )}
      <Field
        label="File"
        hint="PDF, JPEG or PNG, at most 10 MB."
        name="file"
        type="file"
        accept={accepted.join()}
        problem={problems.file}
      />
      {progress !== undefined && (
        <div>
          <label htmlFor="upload-progress">
            {progress < 1 ? "Uploading" : "Checking the file"}
          </label>
          <progress
            id="upload-progress"
            value={progress}
            className="mt-1 block h-3 w-full appearance-none overflow-hidden rounded-full bg-concrete [&::-moz-progress-bar]:bg-green [&::-webkit-progress-bar]:bg-concrete [&::-webkit-progress-value]:bg-green"
          />
        </div>
      )}
      <div>
        <Button type="submit" busy={upload.busy}>
          Upload
        </Button>
      </div>
    </form>
  );
}
