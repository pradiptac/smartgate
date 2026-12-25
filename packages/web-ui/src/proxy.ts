import { NextResponse, type NextRequest } from "next/server";

/**
 * Runs before every page. Sends API calls to the backend, so that the browser sees one
 * origin and the session cookie stays first-party, and adds the security headers. Apps
 * that show or upload files say so, because files go straight to and from the storage.
 */
export function gatepassProxy(
  request: NextRequest,
  { files = false }: { files?: boolean } = {},
): NextResponse {
  const { pathname, search } = request.nextUrl;
  if (pathname.startsWith("/api/v1/")) {
    return NextResponse.rewrite(new URL(pathname + search, apiOrigin()));
  }

  const nonce = Buffer.from(crypto.randomUUID()).toString("base64");
  const development = process.env.NODE_ENV === "development";
  const storage = files ? ` ${storageOrigin()}` : "";
  const policy = [
    "default-src 'self'",
    `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'${development ? " 'unsafe-eval'" : ""}`,
    `style-src 'self' ${development ? "'unsafe-inline'" : `'nonce-${nonce}'`}`,
    // Style attributes carry the organization's colour. They cannot run code.
    "style-src-attr 'unsafe-inline'",
    `img-src 'self' data: blob:${storage}`,
    `connect-src 'self'${storage}`,
    "worker-src 'self'",
    "object-src 'none'",
    "base-uri 'none'",
    "form-action 'self'",
    "frame-ancestors 'none'",
  ].join("; ");

  // Next.js reads the nonce from the request and puts it on its own scripts.
  const headers = new Headers(request.headers);
  headers.set("Content-Security-Policy", policy);
  const response = NextResponse.next({ request: { headers } });
  response.headers.set("Content-Security-Policy", policy);
  response.headers.set("Referrer-Policy", "no-referrer");
  response.headers.set("X-Content-Type-Options", "nosniff");
  response.headers.set("Permissions-Policy", "geolocation=(), microphone=()");
  if (!development) {
    response.headers.set("Strict-Transport-Security", "max-age=31536000; includeSubDomains");
  }
  return response;
}

/** Where browsers reach the file storage, without the path of a bucket. */
function storageOrigin(): string {
  return process.env.GATEPASS_STORAGE_ORIGIN ?? "http://localhost:9000";
}

/** The address of the backend, read when the server runs and not when it is built. */
export function apiOrigin(): string {
  return process.env.GATEPASS_API_ORIGIN ?? "http://localhost:8080";
}
