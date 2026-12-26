"use client";

import { createContext, use, useMemo, type ReactNode } from "react";

import { english, makeWords, type Dictionary, type Language } from "./index";

const LanguageContext = createContext(english);

/** The language of everything inside. Without it, an app speaks English. */
export function LanguageProvider({
  language,
  dictionary,
  children,
}: {
  language: Language;
  /** Left out for English, so that nobody loads a language that they do not read. */
  dictionary?: Dictionary;
  children: ReactNode;
}) {
  const words = useMemo(() => makeWords(language, dictionary), [language, dictionary]);
  return <LanguageContext value={words}>{children}</LanguageContext>;
}

export const useWords = () => use(LanguageContext);
