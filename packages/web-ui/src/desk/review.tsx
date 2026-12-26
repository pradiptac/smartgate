"use client";

import { useInfiniteQuery, useQuery, useQueryClient } from "@tanstack/react-query";
import { FileCheck } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import {
  Button,
  buttonLook,
  Dialog,
  documentNames,
  Field,
  Problem,
  useAction,
  useCan,
  useForm,
  ListState,
} from "../index";

/** What the review window needs to know. A document from the queue always waits. */
interface Reviewable {
  id: string;
  visitor_name: string;
  document_type: Schemas["DocumentType"];
  version: number;
  review_status?: Schemas["ReviewStatus"];
  replaced?: boolean;
  awaits_review?: boolean;
}

/** Shows a document and takes the decision about it. Opening it is recorded. */
export function Review({
  document,
  onClose,
  onDecided,
}: {
  document: Reviewable;
  onClose: () => void;
  onDecided: () => Promise<void>;
}) {
  const { session } = useSession();
  const can = useCan();
  const [rejecting, setRejecting] = useState(false);
  const params = { path: { id: document.id } };
  const verify = useAction(async () => {
    await unwrap(session.api.POST("/reception/documents/{id}/verify", { params }));
    await onDecided();
    onClose();
  });
  const reject = useForm(async ({ reason = "" }) => {
    const body = { reason };
    await unwrap(session.api.POST("/reception/documents/{id}/reject", { params, body }));
    await onDecided();
    onClose();
  });
  const status = document.review_status ?? "pending";
  const open = can("visitor.document.review") && !document.replaced && status !== "rejected";
  const name = documentNames[document.document_type];
  return (
    <Dialog
      wide
      title={`${name} of ${document.visitor_name}${document.version > 1 ? `, version ${document.version}` : ""}`}
      onClose={onClose}
    >
      <Preview id={document.id} name={`${name} of ${document.visitor_name}`} />
      <div className="mt-5 grid gap-5">
        <Problem error={verify.error ?? reject.error} />
        {rejecting ? (
          <form onSubmit={reject.onSubmit} className="grid gap-5">
            <Field
              label="Why do you reject it?"
              hint="The visitor sees this and can send another, for example: the name can't be read."
              name="reason"
              maxLength={300}
              autoComplete="off"
              autoFocus
              required
            />
            <div className="flex flex-wrap gap-3">
              <Button type="submit" busy={reject.busy}>
                Reject document
              </Button>
              <Button look="quiet" onClick={() => setRejecting(false)}>
                Back
              </Button>
            </div>
          </form>
        ) : (
          <div className="flex flex-wrap gap-3">
            {open && (status === "pending" || document.awaits_review) && (
              <Button busy={verify.busy} onClick={() => void verify.run()}>
                Verify
              </Button>
            )}
            {open && (
              <Button look="quiet" onClick={() => setRejecting(true)}>
                Reject
              </Button>
            )}
            <Button look="quiet" onClick={onClose}>
              Close
            </Button>
          </div>
        )}
      </div>
    </Dialog>
  );
}

/** Links stop working after a minute. Offer a new one a little earlier. */
const LINK_LIFETIME = 50_000;

function Preview({ id, name }: { id: string; name: string }) {
  const { session } = useSession();
  const [expired, setExpired] = useState(false);
  const link = useQuery({
    queryKey: ["document-link", id],
    queryFn: () =>
      unwrap(session.api.POST("/reception/documents/{id}/open", { params: { path: { id } } })),
    // Every request is an entry in the audit log, so never repeat it by itself.
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  });
  const loaded = link.dataUpdatedAt;
  useEffect(() => {
    if (!loaded) return;
    const timer = setTimeout(() => setExpired(true), LINK_LIFETIME);
    return () => clearTimeout(timer);
  }, [loaded]);
  const renew = useAction(async () => {
    await link.refetch({ throwOnError: true });
    setExpired(false);
  });
  if (link.error) return <Problem error={link.error} />;
  if (!link.data) return <p className="text-muted">Opening the document</p>;
  const pdf = link.data.mime_type === "application/pdf";
  return (
    <div className="grid justify-items-start gap-3">
      {!pdf && (
        // The link is signed and short-lived, so an image optimizer could not use it.
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={link.data.url}
          alt={name}
          className="max-h-[55vh] min-h-32 w-full rounded-lg bg-concrete object-contain"
        />
      )}
      {expired ? (
        <Button look="quiet" busy={renew.busy} onClick={() => void renew.run()}>
          {pdf ? "Get a new link to the PDF" : "Get a new link to the full size"}
        </Button>
      ) : (
        <a href={link.data.url} target="_blank" rel="noreferrer" className={buttonLook("quiet")}>
          {pdf ? "Open the PDF in a new tab" : "Open full size in a new tab"}
        </a>
      )}
    </div>
  );
}

/** Every document that waits for a decision, the oldest first. */
export function ReviewQueue() {
  const { session } = useSession();
  const queries = useQueryClient();
  const [opened, setOpened] = useState<Schemas["DocumentToReview"]>();
  const list = useInfiniteQuery({
    queryKey: ["documents-to-review"],
    queryFn: ({ pageParam }) =>
      unwrap(
        session.api.GET("/reception/documents/pending", {
          params: { query: { cursor: pageParam } },
        }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    refetchInterval: 30_000,
  });
  const documents = list.data?.pages.flatMap((page) => page.items) ?? [];
  return (
    <>
      <h1 className="text-3xl">Documents to review</h1>
      <div className="mt-6">
        <Problem error={list.error} />
      </div>
      <ListState
        icon={FileCheck}
        loading={list.isPending && "Loading documents"}
        empty={
          list.isSuccess &&
          documents.length === 0 &&
          "Nothing to review. New documents appear here once they pass the malware check."
        }
      >
        {documents.length > 0 && "The longest wait comes first."}
      </ListState>
      {documents.length > 0 && (
        <ul className="rows mt-4">
          {documents.map((document) => (
            <li
              key={document.id}
              className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
            >
              <div className="min-w-0 flex-1 basis-64">
                <p className="font-semibold">
                  {documentNames[document.document_type]}
                  {document.version > 1 && (
                    <span className="font-normal text-muted"> version {document.version}</span>
                  )}
                </p>
                <p className="text-sm text-muted">
                  <Link href={`/visitors/${document.visitor_id}`} className="text-green underline">
                    {document.visitor_name}
                  </Link>
                  {document.location_name && `, ${document.location_name}`}
                </p>
              </div>
              <p className="text-sm text-muted">
                Uploaded {new Date(document.uploaded_at).toLocaleString()}
              </p>
              <Button look="quiet" onClick={() => setOpened(document)}>
                Review
                <span className="sr-only">
                  {" "}
                  {documentNames[document.document_type]} of {document.visitor_name}
                </span>
              </Button>
            </li>
          ))}
        </ul>
      )}
      {list.hasNextPage && (
        <div className="mt-5">
          <Button
            look="quiet"
            busy={list.isFetchingNextPage}
            onClick={() => void list.fetchNextPage()}
          >
            Show more
          </Button>
        </div>
      )}
      {opened && (
        <Review
          document={opened}
          onClose={() => setOpened(undefined)}
          onDecided={async () => {
            await queries.invalidateQueries({ queryKey: ["documents-to-review"] });
            await queries.invalidateQueries({ queryKey: ["documents", opened.visitor_id] });
            await queries.invalidateQueries({ queryKey: ["visits"] });
          }}
        />
      )}
    </>
  );
}
