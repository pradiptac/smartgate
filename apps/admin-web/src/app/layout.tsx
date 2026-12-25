import type { Metadata } from "next";
import { connection } from "next/server";
import type { ReactNode } from "react";

import "./globals.css";

export const metadata: Metadata = { title: "GatePass administration", robots: { index: false } };

export default async function RootLayout({ children }: { children: ReactNode }) {
  // Each request gets its own script nonce, so pages cannot be built in advance.
  await connection();
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
