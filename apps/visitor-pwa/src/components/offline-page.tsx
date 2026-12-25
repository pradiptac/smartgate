"use client";

import { useEffect } from "react";

/** Starts the service worker, which only knows what to show without a connection. */
export function OfflinePage() {
  useEffect(() => {
    if (process.env.NODE_ENV !== "production" || !("serviceWorker" in navigator)) return;
    // The app works without it, for example where private browsing forbids it.
    navigator.serviceWorker.register("/sw.js").catch(() => undefined);
  }, []);
  return null;
}
