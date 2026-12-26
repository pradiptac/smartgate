import type { hi } from "./hi";

export const languages = { en: "English", hi: "हिन्दी" } as const;
export type Language = keyof typeof languages;

export const isLanguage = (name: string | null | undefined): name is Language =>
  name != null && Object.hasOwn(languages, name);

/** The language that a browser asks for first, of those that GatePass speaks. */
export function preferred(accepted: string | null): Language {
  const names = (accepted ?? "").split(",").map((part) => {
    const [name = "", ...rest] = part.trim().toLowerCase().split(";");
    const weight = rest.map((one) => /^\s*q=([\d.]+)$/.exec(one)?.[1]).find(Boolean);
    return { name: name.split("-")[0], weight: Number(weight ?? 1) };
  });
  const wanted = names.sort((a, b) => b.weight - a.weight).filter(({ weight }) => weight > 0);
  return wanted.map(({ name }) => name).find(isLanguage) ?? "en";
}

type Key = keyof typeof hi;
/** What the apps can say in every language as it stands. The English text is its own key. */
export type Text = Exclude<Key, `${string}{${string}`>;
export type Dictionary = Partial<Record<string, string>>;

/** The names in braces in a text. */
type Names<T extends string> = T extends `${string}{${infer Name}}${infer Rest}`
  ? Name | Names<Rest>
  : never;
type Values<T extends string> = [Names<T>] extends [never]
  ? []
  : [values: Record<Names<T>, string | number>];

const fill = (text: string, values: Record<string, string | number> = {}) =>
  text.replace(/\{(\w+)\}/g, (found, name: string) => String(values[name] ?? found));

/** Dates of an English page are English too, in the way that the reader's device writes them. */
const englishDates = () =>
  Intl.DateTimeFormat().resolvedOptions().locale.startsWith("en") ? undefined : "en-IN";

export function makeWords(language: Language, dictionary: Dictionary = {}) {
  const find = (text: string) => (Object.hasOwn(dictionary, text) ? dictionary[text] : undefined);
  return {
    language,
    /** For dates and times. */
    locale: language === "en" ? englishDates() : `${language}-IN`,
    /** Says a text of the app. One without a translation does not compile. */
    t: <T extends Key>(text: T, ...[values]: Values<T>) => fill(find(text) ?? text, values),
    /** Says a message that comes from elsewhere, such as the server. It stays if it is unknown. */
    tell(message: string) {
      const known = find(message);
      if (known !== undefined) return known;
      // The server has filled in the numbers of a message already.
      const numbers = message.match(/\d+/g) ?? [];
      const pattern = numbers.length === 1 && find(message.replace(/\d+/, "{number}"));
      return pattern ? fill(pattern, { number: numbers[0]! }) : message;
    },
  };
}

export type Words = ReturnType<typeof makeWords>;

export const english = makeWords("en");
