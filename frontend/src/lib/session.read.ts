import { api } from "../api/client";
import { problemMessage, SHOWN_REFUSALS } from "./problem";
import { readStored, STORAGE_KEYS } from "./storage";

// Confined sessions need a different remedy from signing in again.
export type AuthProbeKind =
  | "unauthorized"
  | "connection"
  | "installation"
  | "must-change-password"
  | "must-enrol-mfa";

// Kinds that say nothing about the account, only that /me could not be read.
const OUTAGES: ReadonlySet<AuthProbeKind> = new Set([
  "connection",
  "installation",
]);

export class AuthProbeError extends Error {
  readonly kind: AuthProbeKind;
  /** Whether an answer held from before this failure may no longer be shown. */
  readonly endsAnswer: boolean;
  constructor(
    kind: AuthProbeKind,
    message: string,
    endsAnswer = !OUTAGES.has(kind),
  ) {
    super(message);
    this.name = "AuthProbeError";
    this.kind = kind;
    this.endsAnswer = endsAnswer;
  }
  /** The same failure, met once the session had already ended. */
  endingAnswer(): AuthProbeError {
    return new AuthProbeError(this.kind, this.message, true);
  }
}

/** Whether /me answered that no one is signed in. A refused re-read keeps the old data beside it. */
export function sessionRefused(error: unknown): boolean {
  return error instanceof AuthProbeError && error.kind === "unauthorized";
}

function probeKindFor(status: number, code?: string): AuthProbeKind {
  if (status === 503) return "installation";
  if (status >= 500) return "connection";
  if (status === 403 && code === "password_change_required") {
    return "must-change-password";
  }
  if (status === 403 && code === "mfa_enrolment_required") {
    return "must-enrol-mfa";
  }
  return "unauthorized";
}

function codeInProblemBody(error: unknown): string | undefined {
  if (typeof error === "object" && error !== null && "code" in error) {
    const { code } = error as { code?: unknown };
    return typeof code === "string" ? code : undefined;
  }
  return undefined;
}

export async function readSession(signal?: AbortSignal, prepare?: "analytics") {
  const result = await api
    .GET("/me", { signal, params: { query: { prepare } } })
    .catch(() => null);
  if (!result) {
    throw new AuthProbeError("connection", "the API could not be reached");
  }
  const { data, error, response } = result;
  // A refusal whose body reads as empty is still one, and never an outage.
  if (error || !response.ok) {
    throw new AuthProbeError(
      probeKindFor(response.status, codeInProblemBody(error)),
      problemMessage(error),
    );
  }
  if (!data?.user) {
    throw new AuthProbeError("connection", "malformed /me response");
  }
  return data;
}

export async function readPreparedAnalyticsSession(signal?: AbortSignal) {
  const data = await readSession(signal, "analytics");
  return { data, dataUpdatedAt: Date.now() };
}

/** Query meta for a read the startup asks with the probe: sign-in or the lock shows its refusal. */
export const signInShowsRefusal = { [SHOWN_REFUSALS]: [401, 403] };

/** Whether this browser held a session when it last asked. */
export function sessionSeenNow(): boolean {
  return readStored(STORAGE_KEYS.sessionSeen) === "1";
}
