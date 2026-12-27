import { useWords } from "@gatepass/language/react";
import { Checkbox } from "@gatepass/web-ui";

/** The privacy notice, which the visitor accepts before anything is kept. */
export function Notice({ name, text, problem }: { name: string; text: string; problem?: string }) {
  const { t, tell } = useWords();
  return (
    <div>
      <details className="text-sm">
        <summary className="min-h-6 cursor-pointer text-accent underline">
          {t("How {name} uses your details", { name })}
        </summary>
        <p className="mt-2 whitespace-pre-line">{text}</p>
      </details>
      <Checkbox
        name="accept"
        required
        aria-invalid={problem ? true : undefined}
        label={t("I have read and accept this privacy notice.")}
      />
      {problem && <p className="text-sm text-danger">{tell(problem)}</p>}
    </div>
  );
}
