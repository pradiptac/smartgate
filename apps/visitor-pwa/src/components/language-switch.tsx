"use client";

import { Languages } from "lucide-react";
import { useRouter } from "next/navigation";
import { useTransition } from "react";

import { languages } from "@gatepass/language";
import { useWords } from "@gatepass/language/react";
import { buttonLook } from "@gatepass/web-ui";

/** Goes to the other language. What somebody has typed or chosen stays where it is. */
export function LanguageSwitch() {
  const router = useRouter();
  const { language } = useWords();
  const [busy, start] = useTransition();
  const other = language === "en" ? "hi" : "en";
  return (
    <button
      type="button"
      lang={other}
      aria-disabled={busy || undefined}
      onClick={() => {
        const secure = window.location.protocol === "https:" ? "; Secure" : "";
        document.cookie = `language=${other}; Path=/; Max-Age=31536000; SameSite=Lax${secure}`;
        start(() => router.refresh());
      }}
      className={`${buttonLook("quiet")} text-accent aria-disabled:opacity-60`}
    >
      <Languages aria-hidden />
      {languages[other]}
    </button>
  );
}
