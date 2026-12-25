import { Checkbox } from "@gatepass/web-ui";

/** The privacy notice, which the visitor accepts before anything is kept. */
export function Notice({ name, text, problem }: { name: string; text: string; problem?: string }) {
  return (
    <div>
      <details className="text-sm">
        <summary className="min-h-6 cursor-pointer text-green underline">
          How {name} uses your details
        </summary>
        <p className="mt-2 whitespace-pre-line">{text}</p>
      </details>
      <Checkbox
        name="accept"
        required
        aria-invalid={problem ? true : undefined}
        label="I have read and accept this privacy notice."
      />
      {problem && <p className="text-sm text-danger">{problem}</p>}
    </div>
  );
}
