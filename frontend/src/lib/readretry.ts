// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { problemCodeOf, problemStatus } from "./problem";

// Server errors that settle rather than fail: 501 does not support what was
// asked and 505 will not speak this version, so asking again changes nothing.
const SETTLED_SERVER_REFUSALS: ReadonlySet<number> = new Set([501, 505]);

// A gateway that gave up may still be running the model call behind it, and a
// host calendar stays unreadable until the host repairs it.
const SETTLED_CODES: ReadonlySet<string> = new Set([
  "request_timed_out",
  "gateway_unavailable",
  "calendar_unavailable",
]);

/** A fault the server reported that asking again may clear. A failure with no
 *  status never reached the server, and its error state offers a retry. */
export function serverMayRecover(error: unknown): boolean {
  const status = problemStatus(error);
  return (
    status >= 500 &&
    !SETTLED_SERVER_REFUSALS.has(status) &&
    !SETTLED_CODES.has(problemCodeOf(error) ?? "")
  );
}

export type ListReadRetry = Readonly<{
  retry: (failureCount: number, error: Error) => boolean;
  retryDelay: number;
}>;

// A list's reader watches placeholders while it retries, so one quick retry.
export const LIST_READ_RETRY: ListReadRetry = {
  retry: (failureCount, error) => failureCount < 1 && serverMayRecover(error),
  retryDelay: 300,
};
