"use client";

import { useEffect, useState } from "react";

import { useWords } from "@gatepass/language/react";

import { Button, Field, Problem } from "./controls";

export interface Person {
  id: string;
  full_name: string;
  /** What tells people of the same name apart, such as a department. */
  detail?: string;
}

/** Finds a colleague by name. The list below the field says who matches. */
export function PersonPicker({
  label,
  hint,
  problem,
  value,
  onChange,
  search,
}: {
  label: string;
  hint?: string;
  problem?: string;
  value?: Person;
  onChange: (person?: Person) => void;
  /** Must keep its identity between renders. */
  search: (text: string) => Promise<{ people: Person[]; more: boolean }>;
}) {
  const { t } = useWords();
  const [text, setText] = useState("");
  const [result, setResult] = useState<{ for: string; people: Person[]; more: boolean }>();
  const [error, setError] = useState<Error | null>(null);
  const wanted = text.trim();
  const enough = wanted.length >= 3;
  useEffect(() => {
    if (!enough || value) return;
    let current = true;
    const timer = setTimeout(() => {
      search(wanted).then(
        (found) => {
          if (!current) return;
          setError(null);
          setResult({ for: wanted, ...found });
        },
        (cause: Error) => current && setError(cause),
      );
    }, 300);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [enough, wanted, value, search]);
  if (value) {
    return (
      <div>
        <p className="font-semibold">{label}</p>
        <div className="mt-1.5 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-green bg-green-soft py-2 pr-2 pl-3">
          <p className="min-w-0">
            {value.full_name}
            {value.detail && <span className="block text-sm text-muted">{value.detail}</span>}
          </p>
          <Button look="quiet" autoFocus onClick={() => onChange(undefined)}>
            {t("Change")}
            <span className="sr-only"> {label.toLowerCase()}</span>
          </Button>
        </div>
      </div>
    );
  }
  const shown = enough && result ? result : undefined;
  return (
    <div>
      <Field
        label={label}
        hint={hint ?? t("Type at least three letters of the name.")}
        type="search"
        autoComplete="off"
        value={text}
        onChange={(event) => setText(event.target.value)}
        problem={problem}
        // The people are buttons below; Enter must not send a form that is not finished.
        onKeyDown={(event) => event.key === "Enter" && event.preventDefault()}
      />
      <div className="mt-2">
        <Problem error={error} />
      </div>
      <p role="status" className="text-sm text-muted">
        {shown?.for === wanted && shown.people.length === 0 && t("Nobody matches.")}
        {shown?.for === wanted && shown.more && t("More people match. Type more of the name.")}
        <span className="sr-only">
          {shown?.for === wanted &&
            shown.people.length > 0 &&
            t("{number} found. Choose one below.", { number: shown.people.length })}
        </span>
      </p>
      {shown && shown.people.length > 0 && (
        <ul className="mt-1 divide-y divide-line rounded-lg border border-line bg-card">
          {shown.people.map((person) => (
            <li key={person.id}>
              <button
                type="button"
                onClick={() => onChange(person)}
                className="block min-h-11 w-full px-3 py-2 text-left hover:bg-green-soft"
              >
                {person.full_name}
                {person.detail && <span className="block text-sm text-muted">{person.detail}</span>}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
