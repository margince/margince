// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A mail on its way, told by the record it was written from. The send is a
// mutation in the shared cache, so it outlives the panel that started it. A row
// elsewhere on the screen can then say how it stands.

import { useMutationState } from "@tanstack/react-query";
import { ProblemError, problemCodeOf } from "./problem";
import { hadNoBody, isRecord } from "./problembody";

const MAIL_SEND = "email";

export const mailSendKey = (entityId: string) => [MAIL_SEND, entityId] as const;

// How often an answered server error is asked again before the reader hears it.
const ANSWERED_TRIES = 5;

/**
 * Whether to ask again, with the same key, what became of a send. No answer, or
 * a first request still running, leaves it open whether the mail left. The
 * server answers a repeated key with the first result, so no second mail goes.
 */
export function sendStillUnknown(failures: number, error: unknown): boolean {
  if (problemCodeOf(error) === "idempotency_key_in_progress") return true;
  const status = answeredStatus(error);
  return status === 0 || (status >= 500 && failures < ANSWERED_TRIES);
}

// The status that answered a send, or 0 while its outcome is open. A gateway's
// own page or JSON may stand before a first request that still runs. To give up
// on one unlocks the draft, and an edited draft could then go out as a second mail.
function answeredStatus(error: unknown): number {
  if (!(error instanceof ProblemError)) return 0;
  const { problem, httpStatus = 0 } = error;
  if (hadNoBody(problem)) return httpStatus;
  return isRecord(problem) && typeof problem.status === "number"
    ? problem.status
    : 0;
}

export const sendCheckDelay = (failures: number) =>
  Math.min(2_000 * 2 ** failures, 30_000);

/** Records with a mail out, and whether its first answer failed to come. */
export function useMailsOut(): ReadonlyMap<string, "sending" | "checking"> {
  const out = useMutationState({
    filters: { mutationKey: [MAIL_SEND], status: "pending" },
    select: ({ options, state }) =>
      [
        String(options.mutationKey?.[1] ?? ""),
        state.failureCount > 0 || state.isPaused ? "checking" : "sending",
      ] as const,
  });
  return new Map(out);
}
