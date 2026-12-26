import type { Metadata } from "next";
import { connection } from "next/server";
import type { ReactNode } from "react";

import { LanguageProvider } from "@gatepass/language/react";

import { readLanguage } from "@/components/language";
import { LanguageSwitch } from "@/components/language-switch";
import { OfflinePage } from "@/components/offline-page";

import "./globals.css";

export const metadata: Metadata = { title: "GatePass" };

export default async function RootLayout({ children }: { children: ReactNode }) {
  // Each request gets its own script nonce, so pages cannot be built in advance.
  await connection();
  const { language, dictionary } = await readLanguage();
  return (
    <html lang={language}>
      <body>
        <LanguageProvider language={language} dictionary={dictionary}>
          <header className="absolute top-3 right-3 z-20">
            <LanguageSwitch />
          </header>
          {children}
        </LanguageProvider>
        <OfflinePage />
      </body>
    </html>
  );
}
