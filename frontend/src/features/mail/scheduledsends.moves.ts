// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { ifMatch } from "../../api/version";
import type { Translator } from "../../i18n";
import { ProblemError, unwrap, writeMayHaveLanded } from "../../lib/problem";
import type { ScheduledSend } from "./scheduledqueue";
import type { Move } from "./scheduledsends.reschedule";

// No batch endpoint: one write per message, a few at a time, so a long
// selection neither queues behind one request nor floods the server.
const IN_FLIGHT = 4;

type Answer<Item, Written> = Readonly<
  { item: Item } & ({ ok: true; send: Written } | { ok: false; error: unknown })
>;

/** Runs `write` over every item, at most `IN_FLIGHT` at once, keeping their order. */
export async function settleEach<Item, Written>(
  items: readonly Item[],
  write: (item: Item) => Promise<Written>,
): Promise<Answer<Item, Written>[]> {
  const answers: Answer<Item, Written>[] = [];
  const waiting = [...items.entries()];
  const worker = async () => {
    for (let next = waiting.shift(); next; next = waiting.shift()) {
      const [index, item] = next;
      answers[index] = await write(item).then(
        (send): Answer<Item, Written> => ({ item, ok: true, send }),
        (error: unknown): Answer<Item, Written> => ({ item, ok: false, error }),
      );
    }
  };
  await Promise.all(
    Array.from({ length: Math.min(IN_FLIGHT, items.length) }, worker),
  );
  return answers;
}

/**
 * A message to a new moment, pinned to the version the row was drawn from.
 * `fallbackZone` is stored when the move names no zone.
 */
async function patchMove(
  { id, version, at, tz, intent }: Move,
  fallbackZone: string,
  t: Translator,
): Promise<ScheduledSend> {
  const answer = await api.PATCH("/scheduled-sends/{id}", {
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
  });
  const moved = unwrap(answer, t);
  // `unwrap` hands back a failure with no body, such as a proxy's, as no data.
  if (!answer.response.ok) {
    throw new ProblemError(null, t, answer.response.status);
  }
  return moved;
}

/** How one move ended. `moved` carries the row whose version its Undo names. */
export type MoveOutcome = Readonly<
  | { kind: "moved"; send: ScheduledSend }
  | { kind: "refused"; error: unknown }
  | { kind: "notMoved" }
  | { kind: "unconfirmed" }
>;

/**
 * What became of `move`, from its answer or, when that was lost, from the list
 * read after it. `list` is undefined when that read failed.
 */
export function outcomeOf(
  move: Move,
  answer: Readonly<
    { ok: true; send: ScheduledSend } | { ok: false; error: unknown }
  >,
  list: readonly ScheduledSend[] | undefined,
): MoveOutcome {
  if (answer.ok) return { kind: "moved", send: answer.send };
  if (!writeMayHaveLanded(answer.error)) {
    return { kind: "refused", error: answer.error };
  }
  const row = list?.find((send) => send.id === move.id);
  if (!row) return { kind: "unconfirmed" };
  // As instants: the server spells the same moment without the milliseconds.
  const atMoment =
    row.status === "scheduled" &&
    Date.parse(row.scheduled_at) === Date.parse(move.at);
  // The server writes nothing for a move to the moment the message already holds.
  const itsVersion =
    row.version === move.version + 1 || row.version === move.version;
  if (atMoment && itsVersion) return { kind: "moved", send: row };
  return { kind: row.version === move.version ? "notMoved" : "unconfirmed" };
}

const QUEUE_KEY = ["scheduled-sends"] as const;

/** The queue from a read that starts now, or undefined when that read failed. */
export async function rereadQueue(
  queryClient: QueryClient,
): Promise<readonly ScheduledSend[] | undefined> {
  const answered = () =>
    queryClient.getQueryState(QUEUE_KEY)?.dataUpdateCount ?? 0;
  const before = answered();
  // Not trusted by itself: invalidateQueries resolves on a failed or paused
  // read too, and leaves the old rows in the cache.
  await queryClient.invalidateQueries({
    queryKey: QUEUE_KEY,
    refetchType: "all",
  });
  return answered() > before
    ? queryClient.getQueryData<ScheduledSend[]>(QUEUE_KEY)
    : undefined;
}

/**
 * Writes every move and says how each ended. The list is read again once, after
 * the last answer, so what the page says next never stands over old times.
 */
export async function settleMoves(
  moves: readonly Move[],
  fallbackZone: string,
  queryClient: QueryClient,
  t: Translator,
): Promise<MoveOutcome[]> {
  const answers = await settleEach(moves, (move) =>
    patchMove(move, fallbackZone, t),
  );
  const list = await rereadQueue(queryClient);
  return answers.map((answer) => outcomeOf(answer.item, answer, list));
}
