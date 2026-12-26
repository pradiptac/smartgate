import { cookies, headers } from "next/headers";
import { cache } from "react";

import {
  isLanguage,
  makeWords,
  preferred,
  type Dictionary,
  type Language,
} from "@gatepass/language";
import { hi } from "@gatepass/language/hi";

const dictionaries: Record<Language, Dictionary | undefined> = { en: undefined, hi };

/** The language that this visitor has chosen, or else the one of their browser. */
export const readLanguage = cache(async () => {
  const chosen = (await cookies()).get("language")?.value;
  const language = isLanguage(chosen)
    ? chosen
    : preferred((await headers()).get("accept-language"));
  return { language, dictionary: dictionaries[language] };
});

/** What pages say that are written on the server. */
export async function serverWords() {
  const { language, dictionary } = await readLanguage();
  return makeWords(language, dictionary);
}
