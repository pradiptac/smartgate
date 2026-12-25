import { useLinkingURL } from "expo-linking";
import { router } from "expo-router";
import { useState } from "react";

import type { SessionStatus } from "@gatepass/api-client";

const uuid = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;

/** Anybody can make a link, so only the shape of an ID gets any further. */
export const isId = (id: unknown): id is string => typeof id === "string" && uuid.test(id);

/** The visit that a link such as gatepass-employee://visits/{id} names. */
export function visitInLink(url: string | null) {
  const id = url && /^[a-z][a-z0-9+.-]*:\/\/(?:[^/]*\/)?visits\/([^/?#]+)/i.exec(url)?.[1];
  return isId(id) ? id : undefined;
}

export const openVisit = (id: string) => router.push({ pathname: "/visits/[id]", params: { id } });

/**
 * The visit of a link that somebody opened before they signed in. If they were signed in,
 * the router has followed the link by itself.
 */
export function useWaitingLink(status: SessionStatus) {
  const url = useLinkingURL();
  const [waiting, setWaiting] = useState<string>();
  // The phone keeps naming the last link, which is not for whoever signs in next.
  const [followed, setFollowed] = useState<string | null>(null);
  if (status === "signed_in") {
    if (url !== followed) setFollowed(url);
  } else if (status !== "restoring") {
    const id = url === followed ? undefined : visitInLink(url);
    if (id !== waiting) setWaiting(id);
  }
  return waiting;
}
