import type { components } from "./schema";

type Envelope = components["schemas"]["Error"];

/** Every failed call throws this. `message` is written for the person using the app. */
export class ApiError extends Error {
  override name = "ApiError";
  constructor(
    /** 0 when the server could not be reached. */
    readonly status: number,
    /** Stable, unlike the message. Compare this in code. */
    readonly code: string,
    message: string,
    readonly fields: Readonly<Record<string, string>> = {},
    /** What support needs to find the request in the logs. */
    readonly requestId?: string,
  ) {
    super(message);
  }
}

export function unreachable(): ApiError {
  return new ApiError(
    0,
    "UNREACHABLE",
    "GatePass can't be reached. Check your connection and try again.",
  );
}

/** Reads an error response, including one that a proxy produced and not the API. */
export function toApiError(status: number, body: unknown): ApiError {
  const error = (body as Partial<Envelope> | undefined)?.error;
  if (!error?.code) {
    return new ApiError(
      status,
      "UNEXPECTED_RESPONSE",
      "Something went wrong. Try again in a minute.",
    );
  }
  return new ApiError(status, error.code, error.message, error.fields, error.request_id);
}

/** Turns the result of a client call into its data, or throws an ApiError. */
export async function unwrap<T>(
  call: Promise<{ data?: T; error?: unknown; response: Response }>,
): Promise<T> {
  const { data, error, response } = await call.catch((cause: unknown) => {
    throw cause instanceof ApiError ? cause : unreachable();
  });
  if (!response.ok) throw toApiError(response.status, error);
  return data as T;
}
