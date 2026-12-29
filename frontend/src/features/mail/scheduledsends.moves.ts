// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { ifMatch } from "../../api/version";
import type { Translator } from "../../i18n";
import { SCHEDULED_SENDS_KEY } from "../../lib/activitykeys";
import {
  logUnexpectedError,
  problemCodeOf,
  unwrap,
  writeMayHaveLanded,
} from "../../lib/problem";
import type { ScheduledSend } from "./scheduledqueue";
import type { Move } from "./scheduledsends.reschedule";

/**
 * A message to a new moment, pinned to the version the row was drawn from.
 * `fallbackZone` is stored when the move names no zone.
 */
async function patchMove(
  { id, version, at, tz, intent }: Move,
  fallbackZone: string,
  t: Translator,
): Promise<ScheduledSend> {
  return unwrap(
    await api.PATCH("/scheduled-sends/{id}", {
      // Not a hand-written header: `census/rules/if-match-coverage.census.ts`
      // looks for this call, and reads any other spelling as no precondition.
      params: { path: { id }, ...ifMatch(version) },
      // The zone travels by name beside the instant, so a message scheduled
      // across a DST boundary arrives at the wall time the rep meant.
      body: {
        scheduled_at: at,
        scheduled_tz: tz ?? fallbackZone,
        scheduled_intent: intent,
      },
    }),
    t,
  );
}

type Moved = Readonly<{ kind: "moved"; send: ScheduledSend }>;
type Refused = Readonly<{ kind: "refused"; error: unknown }>;
/** A write with no usable answer, and the zone it asked for. */
type Lost = Readonly<{
  kind: "lost";
  move: Move;
  zone: string;
  error: unknown;
}>;

export type MoveAnswer = Moved | Refused | Lost;

/** How one move ended. `moved` carries the row whose version its Undo names. */
export type MoveOutcome =
  | Moved
  | Refused
  // `version` is the one the move was sent at, which the row still had.
  | Readonly<{ kind: "notMoved"; version: number; error: unknown }>
  | Readonly<{ kind: "unconfirmed"; error: unknown }>;

/** Writes one move and says what its answer alone can say. It never rejects. */
export async function sendMove(
  move: Move,
  fallbackZone: string,
  t: Translator,
): Promise<MoveAnswer> {
  try {
    return { kind: "moved", send: await patchMove(move, fallbackZone, t) };
  } catch (error) {
    // This write is one transaction, so contention rolled all of it back.
    const rolledBack = problemCodeOf(error) === "write_contention";
    if (rolledBack || !writeMayHaveLanded(error)) {
      return { kind: "refused", error };
    }
    // It may be a bug of this client's, and the page words only the outcome.
    logUnexpectedError(error);
    return { kind: "lost", move, zone: move.tz ?? fallbackZone, error };
  }
}

/**
 * How a move ended. A lost one is judged by the `list` read after it, which is
 * undefined when that read failed.
 */
export function outcomeOf(
  answer: MoveAnswer,
  list: readonly ScheduledSend[] | undefined,
): MoveOutcome {
  if (answer.kind !== "lost") return answer;
  const { move, zone, error } = answer;
  const row = list?.find((send) => send.id === move.id);
  if (!row) return { kind: "unconfirmed", error };
  // As instants: the server spells the same moment without the milliseconds.
  const asSent =
    row.status === "scheduled" &&
    row.scheduled_tz === zone &&
    Date.parse(row.scheduled_at) === Date.parse(move.at);
  const untouched = row.version === move.version;
  // Untouched and as sent, the message already had this moment and zone, so the
  // move has nothing left to do.
  if (asSent && (untouched || row.version === move.version + 1)) {
    return { kind: "moved", send: row };
  }
  return untouched
    ? { kind: "notMoved", version: move.version, error }
    : { kind: "unconfirmed", error };
}

/** The queue from a read that starts now, or undefined when that read failed. */
export async function rereadQueue(
  queryClient: QueryClient,
): Promise<readonly ScheduledSend[] | undefined> {
  const readCount = () =>
    queryClient.getQueryState(SCHEDULED_SENDS_KEY)?.dataUpdateCount ?? 0;
  const before = readCount();
  // The move waits for the list alone, not for History's pages.
  void queryClient.invalidateQueries({
    queryKey: SCHEDULED_SENDS_KEY,
    predicate: ({ queryKey }) => queryKey.length > SCHEDULED_SENDS_KEY.length,
  });
  // Not trusted by itself: invalidateQueries resolves on a failed or paused
  // read too, and leaves the old rows in the cache.
  await queryClient.invalidateQueries({
    queryKey: SCHEDULED_SENDS_KEY,
    exact: true,
    refetchType: "all",
  });
  return readCount() > before
    ? queryClient.getQueryData<ScheduledSend[]>(SCHEDULED_SENDS_KEY)
    : undefined;
}
