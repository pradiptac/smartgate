import { getLocales } from "expo-localization";
import * as SecureStore from "expo-secure-store";
import { createContext, use, useState, type ReactNode } from "react";

import { isLanguage, languages, type Language } from "@gatepass/language";
import { hi } from "@gatepass/language/hi";
import { LanguageProvider } from "@gatepass/language/react";
import { Choice } from "@gatepass/mobile-ui";

const KEY = "gatepass.language";

/** The language chosen on this phone, or else the first one of the phone that GatePass speaks. */
function remembered(): Language {
  try {
    const chosen = SecureStore.getItem(KEY);
    if (isLanguage(chosen)) return chosen;
  } catch {
    // The phone's store can be out of reach. The app works without it.
  }
  return (
    getLocales()
      .map(({ languageCode }) => languageCode)
      .find(isLanguage) ?? "en"
  );
}

const ChooseContext = createContext<{ language: Language; choose: (next: Language) => void }>({
  language: "en",
  choose: () => {},
});

/** Everything inside speaks the language of whoever holds the phone. */
export function AppLanguage({ children }: { children: ReactNode }) {
  const [language, setLanguage] = useState(remembered);
  const choose = (next: Language) => {
    setLanguage(next);
    void SecureStore.setItemAsync(KEY, next).catch(() => undefined);
  };
  return (
    <ChooseContext value={{ language, choose }}>
      <LanguageProvider language={language} dictionary={language === "hi" ? hi : undefined}>
        {children}
      </LanguageProvider>
    </ChooseContext>
  );
}

/** Each language stands under its own name, for somebody who cannot read the present one. */
export function LanguageChoice() {
  const { language, choose } = use(ChooseContext);
  return (
    <Choice
      label="Language / भाषा"
      options={Object.entries(languages).map(([value, label]) => ({
        value: value as Language,
        label,
      }))}
      value={language}
      onChange={choose}
    />
  );
}
