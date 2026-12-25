import type { Metadata } from "next";
import { connection } from "next/server";
import type { ReactNode } from "react";

import { OfflinePage } from "@/components/offline-page";

import "./globals.css";

export const metadata: Metadata = { title: "GatePass" };

export default async function RootLayout({ children }: { children: ReactNode }) {
  // Each request gets its own script nonce, so pages cannot be built in advance.
  await connection();
  return (
    <html lang="en">
      <body>
        {children}
        <OfflinePage />
      </body>
    </html>
  );
}
