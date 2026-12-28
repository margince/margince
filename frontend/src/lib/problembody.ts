// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Readers of an RFC-7807 problem body. They import nothing from the screens,
// so lib/problem.ts can re-export them without an import cycle.

// An array is an object too, but no body field read here is ever one.
export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

// problemDetails reaches a problem's free-form `details` object, or null when
// the body has none or is not shaped like a problem at all.
export function problemDetails(
  problem: unknown,
): Record<string, unknown> | null {
  return isRecord(problem) && isRecord(problem.details)
    ? problem.details
    : null;
}

// Pull the collided record's id + code out of a duplicate (409) problem body,
// or null when absent / not a duplicate / the row isn't caller-visible.
export function problemExistingId(
  problem: unknown,
): { id: string; code: string } | null {
  const code = problemCode(problem);
  const id = problemDetails(problem)?.existing_id;
  return code && typeof id === "string" && id !== "" ? { id, code } : null;
}

// problemRequestId is the server's X-Request-Id, which the API client copies
// into the body of a failed answer (api/requestreference.ts). Null when the
// answer had none, as a proxy's own failure has not.
export function problemRequestId(problem: unknown): string | null {
  return isRecord(problem) &&
    typeof problem.request_id === "string" &&
    problem.request_id !== ""
    ? problem.request_id
    : null;
}

// problemCode pulls the RFC-7807 `code` out of a problem body, or null when
// absent. A caller keys on the server condition (e.g. webhooks_not_configured),
// not the bare HTTP status, which a transient dependency failure can share.
export function problemCode(problem: unknown): string | null {
  return isRecord(problem) && typeof problem.code === "string"
    ? problem.code
    : null;
}

// One assertion a 422 makes about one submitted field. Every validation
// problem carries the top-level `code` "validation_error", so `problemCode`
// cannot tell two refusals apart. Only the field + code pair names the rule.
export type FieldProblem = Readonly<{
  field: string;
  code: string;
  message: string;
  // The limit a too_long refusal names. Absent from an older server.
  max?: number;
  // The values the code's sentence names, by name. Absent when it names none.
  params?: Readonly<Record<string, string>>;
}>;

// The top-level code every 422 carries. httperr.Validation is the only
// emitter of the per-field `details.errors[]` shape below.
const VALIDATION_PROBLEM_CODE = "validation_error";

// Pull `details.errors[]` out of a validation problem body, dropping any entry
// that is not a complete {field, code, message}. Filling its holes with empty
// strings would let a caller key on a rule the server never asserted.
// The validation code is required because `details` is a free-form extension
// any problem may carry, and an unrelated `errors` array must not read as one.
export function problemFieldErrors(problem: unknown): FieldProblem[] {
  if (problemCode(problem) !== VALIDATION_PROBLEM_CODE) return [];
  const errors = problemDetails(problem)?.errors;
  if (!Array.isArray(errors)) return [];
  const out: FieldProblem[] = [];
  for (const entry of errors) {
    if (!isRecord(entry)) continue;
    const { field, code, message, max } = entry;
    if (
      typeof field === "string" &&
      typeof code === "string" &&
      typeof message === "string"
    ) {
      const params = stringParams(entry.params);
      out.push({
        field,
        code,
        message,
        ...(typeof max === "number" && max > 0 ? { max } : null),
        ...(params ? { params } : null),
      });
    }
  }
  return out;
}

// Only the string values: a sentence puts each one in as it is.
function stringParams(value: unknown): Readonly<Record<string, string>> | null {
  if (!isRecord(value)) return null;
  const entries = Object.entries(value).filter(
    (pair): pair is [string, string] => typeof pair[1] === "string",
  );
  return entries.length > 0 ? Object.fromEntries(entries) : null;
}

// A field with words in it, or null: one present but blank says nothing.
export function readableField(value: unknown): string | null {
  return typeof value === "string" && value.trim() !== "" ? value : null;
}

// Whether a body says why, in words or a code, as every problem of the server's
// does. A proxy's own answer says neither.
export function saysWhy(problem: unknown): boolean {
  if (!isRecord(problem)) return false;
  const why =
    readableField(problemCode(problem)) ??
    readableField(problem.title) ??
    readableField(problem.detail);
  return why !== null;
}

/**
 * What the status of a failure with no body still says. After a 5xx the request
 * may have run. A 4xx came from a proxy, since the server words its own, and
 * says nothing about the reader's rights or the record.
 */
export function statusWithoutBody(status: number): number | undefined {
  return status >= 500 ? status : undefined;
}

/**
 * Whether a failed answer came with no body. Read from the mark that
 * `problemWithoutBody` leaves: a gateway's own JSON may have any other shape.
 */
export function hadNoBody(problem: unknown): boolean {
  return !problem || (isRecord(problem) && problem.noBody === true);
}

/** The problem body for a failed answer that came with none. */
export function problemWithoutBody(status: number): Record<string, unknown> {
  return {
    type: "about:blank",
    status: statusWithoutBody(status),
    noBody: true,
  };
}
