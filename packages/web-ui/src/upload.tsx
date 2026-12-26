"use client";

import { useState, type FormEvent, type ReactNode } from "react";

import { ApiError, type Schemas } from "@gatepass/api-client";
import type { Text } from "@gatepass/language";
import { useWords } from "@gatepass/language/react";

import { Button, Field, Problem, Select } from "./controls";
import { useAction } from "./use-action";

export const documentNames: Record<Schemas["DocumentType"], Text> = {
  driving_licence: "Driving licence",
  passport: "Passport",
  voter_id: "Voter ID",
  pan: "PAN card",
  aadhaar_masked: "Aadhaar, masked",
  company_id: "Company ID",
  other: "Other document",
};

const MAX_BYTES = 10 * 1024 * 1024;
const accepted: Schemas["DocumentMimeType"][] = ["application/pdf", "image/jpeg", "image/png"];

/** What the API has to know about a file before it is sent. */
export interface ChosenDocument {
  announce: {
    document_type: Schemas["DocumentType"];
    mime_type: Schemas["DocumentMimeType"];
    file_size_bytes: number;
  };
  file: File;
}

interface FileProblems {
  document_type?: Text;
  file?: Text;
}

/** Reads the fields of DocumentFields, or says what is wrong with them. */
export function readDocument(
  form: HTMLFormElement,
  type?: Schemas["DocumentType"],
): { chosen?: ChosenDocument; problems: FileProblems } {
  const values = new FormData(form);
  const document_type = type ?? String(values.get("document_type") ?? "");
  const file = values.get("file");
  const problems: FileProblems = {};
  if (!document_type) problems.document_type = "Choose a type of document.";
  if (!(file instanceof File) || !file.size) problems.file = "Choose a file.";
  else if (!(accepted as string[]).includes(file.type)) {
    problems.file = "Choose a PDF, JPEG or PNG file.";
  } else if (file.size > MAX_BYTES) problems.file = "Choose a file of at most 10 MB.";
  if (problems.document_type || problems.file) return { problems };
  const sent = file as File;
  return {
    problems,
    chosen: {
      announce: {
        document_type: document_type as Schemas["DocumentType"],
        mime_type: sent.type as Schemas["DocumentMimeType"],
        file_size_bytes: sent.size,
      },
      file: sent,
    },
  };
}

/** Sends a file straight to the storage and reports how much of it has arrived. */
export function sendFile(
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

/** Asks for the type of an identity document and its file. */
export function DocumentFields({
  problems,
  withType = true,
}: {
  problems: FileProblems;
  withType?: boolean;
}) {
  const { t } = useWords();
  return (
    <>
      {withType && (
        <Select
          label={t("Type of document")}
          hint={t("Hide all but the last four digits of an Aadhaar number before you scan it.")}
          name="document_type"
          defaultValue=""
          problem={problems.document_type}
        >
          <option value="">{t("Choose one")}</option>
          {Object.entries(documentNames).map(([type, name]) => (
            <option key={type} value={type}>
              {t(name)}
            </option>
          ))}
        </Select>
      )}
      <Field
        label={t("File")}
        hint={t("PDF, JPEG or PNG, at most 10 MB.")}
        name="file"
        type="file"
        accept={accepted.join()}
        problem={problems.file}
      />
    </>
  );
}

export function UploadProgress({ share }: { share?: number }) {
  const { t } = useWords();
  if (share === undefined) return null;
  return (
    <div>
      <label htmlFor="upload-progress">{t(share < 1 ? "Uploading" : "Checking the file")}</label>
      <progress
        id="upload-progress"
        value={share}
        className="mt-1 block h-3 w-full appearance-none overflow-hidden rounded-full bg-concrete [&::-moz-progress-bar]:bg-green [&::-webkit-progress-bar]:bg-concrete [&::-webkit-progress-value]:bg-green"
      />
    </div>
  );
}

/** A form that uploads one document. `send` does the calls to the API. */
export function UploadForm({
  type,
  send,
  children,
}: {
  /** Set for a new version of a document, which keeps its type. */
  type?: Schemas["DocumentType"];
  send: (
    chosen: ChosenDocument,
    onProgress: (share: number) => void,
    form: FormData,
  ) => Promise<void>;
  children?: ReactNode;
}) {
  const { t } = useWords();
  const [share, setShare] = useState<number>();
  const [problems, setProblems] = useState<FileProblems>({});
  const upload = useAction(async (chosen: ChosenDocument, form: FormData) => {
    setShare(0);
    try {
      await send(chosen, setShare, form);
    } finally {
      setShare(undefined);
    }
  });
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const read = readDocument(event.currentTarget, type);
    setProblems(read.problems);
    if (read.chosen) void upload.run(read.chosen, new FormData(event.currentTarget));
  };
  return (
    <form noValidate onSubmit={submit} className="grid gap-5">
      <Problem error={upload.error} />
      <DocumentFields problems={problems} withType={!type} />
      {children}
      <UploadProgress share={share} />
      <div>
        <Button type="submit" busy={upload.busy}>
          {t("Upload")}
        </Button>
      </div>
    </form>
  );
}
