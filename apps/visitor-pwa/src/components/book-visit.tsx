"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";

import { ApiError, unwrap, type Schemas } from "@gatepass/api-client";
import type { Text } from "@gatepass/language";
import { useWords } from "@gatepass/language/react";
import {
  Button,
  DocumentFields,
  Field,
  PassCard,
  PersonPicker,
  Problem,
  readDocument,
  readTimes,
  Select,
  sendFile,
  TimeFields,
  UploadProgress,
  useForm,
  visitTime,
  type ChosenDocument,
  type Person,
  Steps,
  PageLoading,
} from "@gatepass/web-ui";

import { api } from "./api";
import { ContactVerification, type Tenant, type VerifiedContact } from "./contact-verification";
import { Notice } from "./notice";

interface Visit {
  location: { id: string; name: string; timezone: string };
  host: Person;
  category?: Schemas["VisitCategory"];
  purpose: string;
  scheduled_start: string;
  scheduled_end: string;
}

/** Books a visit: a verified contact, then whom and when, then who comes. */
export function BookVisit({ tenant }: { tenant: Tenant }) {
  const { t } = useWords();
  const [contact, setContact] = useState<VerifiedContact>();
  const [visit, setVisit] = useState<Visit>();
  const [changing, setChanging] = useState(false);
  const card = { issuer: tenant.name, strapColor: tenant.brand_color };
  if (!contact) return <ContactVerification tenant={tenant} onVerified={setContact} />;
  const first = !visit || changing;
  return (
    <PassCard
      {...card}
      steps={<Steps at={first ? 2 : 3} of={3} />}
      title={t(first ? "Whom do you want to meet?" : "Who is coming?")}
    >
      {first && (
        <VisitStep
          tenant={tenant}
          visit={visit}
          onDone={(next) => {
            setVisit(next);
            setChanging(false);
          }}
        />
      )}
      {/* It stays, so that names and the chosen file are still there after a change. */}
      {visit && (
        <div hidden={changing}>
          <PeopleStep
            tenant={tenant}
            contact={contact}
            visit={visit}
            onChange={() => setChanging(true)}
            onUnverified={() => setContact(undefined)}
          />
        </div>
      )}
    </PassCard>
  );
}

type Choices = {
  locations: Visit["location"][];
  categories: Schemas["VisitCategory"][];
};

function VisitStep({
  tenant,
  visit,
  onDone,
}: {
  tenant: Tenant;
  visit?: Visit;
  onDone: (visit: Visit) => void;
}) {
  const { t } = useWords();
  const [choices, setChoices] = useState<Choices>();
  const [failed, setFailed] = useState<Error | null>(null);
  const [chosen, setChosen] = useState(visit?.location.id ?? "");
  const [host, setHost] = useState(visit?.host);
  const path = { tenantSlug: tenant.slug };
  useEffect(() => {
    const params = { path: { tenantSlug: tenant.slug } };
    Promise.all([
      unwrap(api.GET("/public/{tenantSlug}/locations", { params })),
      unwrap(api.GET("/public/{tenantSlug}/categories", { params })),
    ]).then(
      ([locations, categories]) =>
        setChoices({ locations: locations.items, categories: categories.items }),
      setFailed,
    );
  }, [tenant.slug]);
  const only = choices?.locations.length === 1 ? choices.locations[0] : undefined;
  const location = only ?? choices?.locations.find((l) => l.id === chosen);
  const search = useCallback(
    async (text: string) => {
      const query = { search: text, location_id: location?.id };
      const params = { path: { tenantSlug: tenant.slug }, query };
      const { items, more } = await unwrap(api.GET("/public/{tenantSlug}/employees", { params }));
      const people = items.map(({ id, full_name, designation, department_name }) => ({
        id,
        full_name,
        detail: [designation, department_name].filter(Boolean).join(", "),
      }));
      return { people, more };
    },
    [tenant.slug, location?.id],
  );
  const form = useForm(async (values) => {
    const missing: Record<string, Text> = {};
    if (!location) missing.location_id = "Choose where you want to go.";
    if (!host) missing.host = "Choose the person from the list.";
    if (!values.purpose) missing.purpose = "Say what the visit is about.";
    let times = {};
    try {
      times = readTimes(values, location?.timezone ?? "UTC");
    } catch (error) {
      Object.assign(missing, (error as ApiError).fields);
    }
    if (Object.keys(missing).length > 0) {
      throw new ApiError(422, "INVALID_REQUEST", "Some details need to be corrected.", missing);
    }
    onDone({
      ...(times as Pick<Visit, "scheduled_start" | "scheduled_end">),
      location: location!,
      host: host!,
      category: choices?.categories.find((c) => c.id === values.category),
      purpose: values.purpose!,
    });
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  if (!choices) {
    return failed ? <Problem error={failed} /> : <PageLoading>{t("Loading")}</PageLoading>;
  }
  if (choices.locations.length === 0) {
    return (
      <p>
        {t("{organization} has no location that takes visitors at the moment.", {
          organization: tenant.name,
        })}
      </p>
    );
  }
  return (
    <form noValidate onSubmit={form.onSubmit} className="grid gap-5">
      <Problem error={form.error} />
      {!only && (
        <Select
          label={t("Location")}
          value={chosen}
          onChange={(event) => {
            setChosen(event.target.value);
            setHost(undefined); // They may not work there.
          }}
          problem={problems.location_id}
        >
          <option value="">{t("Choose one")}</option>
          {choices.locations.map((l) => (
            <option key={l.id} value={l.id}>
              {l.name}
            </option>
          ))}
        </Select>
      )}
      {location && (
        <PersonPicker
          key={path.tenantSlug + location.id}
          label={t("Person to meet")}
          value={host}
          onChange={setHost}
          search={search}
          problem={problems.host}
        />
      )}
      <TimeFields
        start={visit?.scheduled_start}
        end={visit?.scheduled_end}
        zone={location?.timezone}
        error={form.error}
      />
      {choices.categories.length > 0 && (
        <Select label={t("Type of visit")} name="category" defaultValue={visit?.category?.id ?? ""}>
          <option value="">{t("General visit")}</option>
          {choices.categories.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </Select>
      )}
      <Field
        label={t("Purpose")}
        hint={t("For example: interview, delivery or a meeting about an order.")}
        name="purpose"
        maxLength={200}
        autoComplete="off"
        defaultValue={visit?.purpose}
        problem={problems.purpose}
      />
      <Button type="submit">{t("Continue")}</Button>
    </form>
  );
}

function PeopleStep({
  tenant,
  contact,
  visit,
  onChange,
  onUnverified,
}: {
  tenant: Tenant;
  contact: VerifiedContact;
  visit: Visit;
  onChange: () => void;
  onUnverified: () => void;
}) {
  const router = useRouter();
  const words = useWords();
  const { t, tell } = words;
  const element = useRef<HTMLFormElement>(null);
  const [companions, setCompanions] = useState<number[]>([]);
  const [share, setShare] = useState<number>();
  const [fileProblems, setFileProblems] = useState({});
  // A second attempt sends neither the file nor the booking twice.
  const uploaded = useRef<{ file: File; type: string; id: string }>(undefined);
  const attempt = useRef<{ body: string; key: string }>(undefined);
  const needsDocument = visit.category?.requires_document ?? true;
  const path = { tenantSlug: tenant.slug };

  const upload = async ({ announce, file }: ChosenDocument) => {
    const before = uploaded.current;
    if (before?.file === file && before.type === announce.document_type) return before.id;
    const { verification_token } = contact;
    setShare(0);
    try {
      const started = await unwrap(
        api.POST("/public/{tenantSlug}/documents/presign", {
          params: { path },
          body: { ...announce, verification_token },
        }),
      );
      await sendFile(started.upload, file, setShare);
      await unwrap(
        api.POST("/public/{tenantSlug}/documents/{id}/complete", {
          params: { path: { ...path, id: started.id } },
          body: { verification_token },
        }),
      );
      uploaded.current = { file, type: announce.document_type, id: started.id };
      return started.id;
    } finally {
      setShare(undefined);
    }
  };

  const form = useForm(async (values) => {
    const problems: Record<string, Text> = {};
    if (!values.full_name) problems.full_name = "Enter your name.";
    const names = companions.map((n) => values[`companion-${n}`] ?? "");
    if (names.some((name) => !name)) {
      problems.companions = "Enter the name of everyone who comes along.";
    }
    if (tenant.privacy_notice && values.accept !== "on") {
      problems.privacy_notice_version = "Accept the notice to send your request.";
    }
    const document = needsDocument ? readDocument(element.current!) : undefined;
    setFileProblems(document?.problems ?? {});
    if (Object.keys(problems).length > 0 || (document && !document.chosen)) {
      throw new ApiError(422, "INVALID_REQUEST", "Some details need to be corrected.", problems);
    }
    const document_ids = document?.chosen ? [await upload(document.chosen)] : [];
    const body = {
      location_id: visit.location.id,
      meeting_employee_id: visit.host.id,
      category_id: visit.category?.id ?? null,
      purpose: visit.purpose,
      scheduled_start: visit.scheduled_start,
      scheduled_end: visit.scheduled_end,
      visitor: {
        full_name: values.full_name!,
        organization_name: values.organization || null,
        contact,
      },
      companions: names.map((full_name) => ({ full_name })),
      document_ids,
      privacy_notice_version: tenant.privacy_notice ? tenant.privacy_notice_version : null,
    };
    const text = JSON.stringify(body);
    if (attempt.current?.body !== text) {
      attempt.current = { body: text, key: crypto.randomUUID() };
    }
    const { public_token } = await unwrap(
      api.POST("/public/{tenantSlug}/bookings", {
        params: { path, header: { "Idempotency-Key": attempt.current.key } },
        body,
      }),
    );
    router.replace(`/${tenant.slug}/booking#${public_token}`);
  });
  const problems = form.error instanceof ApiError ? form.error.fields : {};
  // These belong to the page before.
  const elsewhere = ["location_id", "meeting_employee_id", "category_id", "purpose"]
    .concat("scheduled_start", "scheduled_end")
    .flatMap((field) => problems[field] ?? []);
  const unverified = form.error instanceof ApiError && form.error.code === "CONTACT_NOT_VERIFIED";
  return (
    <form ref={element} noValidate onSubmit={form.onSubmit} className="grid gap-5">
      <div className="rounded-xl border border-line bg-concrete px-4 py-3">
        <p className="font-semibold">{visit.host.full_name}</p>
        <p>
          {visitTime(visit.scheduled_start, visit.scheduled_end, visit.location.timezone, words)}
        </p>
        <p className="text-muted">{visit.location.name}</p>
        <button
          type="button"
          onClick={onChange}
          className="mt-1 min-h-11 font-semibold text-green underline"
        >
          {t("Change the visit")}
        </button>
      </div>
      <Problem error={form.error} />
      {elsewhere.length > 0 && (
        <p className="text-danger">
          {elsewhere.map(tell).join(" ")} {t("Use “Change the visit” to correct it.")}
        </p>
      )}
      {unverified && (
        <Button look="quiet" onClick={onUnverified}>
          {t("Verify your contact again")}
        </Button>
      )}
      <Field
        label={t("Your full name")}
        name="full_name"
        autoComplete="name"
        problem={problems.full_name}
      />
      <Field
        label={t("Organization (optional)")}
        name="organization"
        autoComplete="organization"
        problem={problems.organization}
      />
      {companions.map((n, i) => (
        <div key={n} className="grid gap-2">
          <Field
            label={t("Person {number}", { number: i + 2 })}
            name={`companion-${n}`}
            autoComplete="off"
            autoFocus
          />
          <button
            type="button"
            onClick={() => setCompanions(companions.filter((other) => other !== n))}
            className="min-h-11 justify-self-start text-green underline"
          >
            {t("Remove person {number}", { number: i + 2 })}
          </button>
        </div>
      ))}
      {problems.companions && <p className="text-sm text-danger">{tell(problems.companions)}</p>}
      {companions.length < 10 && (
        <Button
          look="quiet"
          onClick={() => setCompanions([...companions, (companions.at(-1) ?? 0) + 1])}
        >
          {t("Add someone who comes along")}
        </Button>
      )}
      {needsDocument && (
        <fieldset className="grid gap-5 border-t border-line pt-5">
          <legend className="sr-only">{t("Your identity document")}</legend>
          <p>
            {t("Reception checks your identity document before you enter. {name} can’t see it.", {
              name: visit.host.full_name,
            })}
          </p>
          <DocumentFields problems={fileProblems} />
        </fieldset>
      )}
      {tenant.privacy_notice && (
        <Notice
          name={tenant.name}
          text={tenant.privacy_notice}
          problem={problems.privacy_notice_version}
        />
      )}
      <UploadProgress share={share} />
      <Button type="submit" busy={form.busy}>
        {t("Request visit")}
      </Button>
    </form>
  );
}
