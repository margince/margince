// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

// The order in which this tab's reader decided who may read a thread. A message
// can offer to repeat or take back a decision long after it was made. A newer
// decision must end that offer. Decisions made in another tab are not seen.

type ThreadTarget = components["schemas"]["ThreadAudienceTarget"];

let latest = 0;
const decidedAt = new Map<string, number>();
const watching = new Set<() => void>();

// A stand-in decides a colleague's hold, which leaves the reader's own as it is.
const holdOf = ({ thread_key, on_behalf_of }: ThreadTarget) =>
  JSON.stringify([thread_key, on_behalf_of ?? null]);

/**
 * A decision's place in the order. Take it at the press, not at the answer: a
 * slow write can fail after a newer one has already succeeded.
 */
export function nextDecision(): number {
  latest += 1;
  return latest;
}

/** Records that the server carried out decision `order` for `targets`. */
export function recordDecision(
  order: number,
  targets: readonly ThreadTarget[],
): void {
  for (const target of targets) {
    const hold = holdOf(target);
    decidedAt.set(hold, Math.max(order, decidedAt.get(hold) ?? 0));
  }
  for (const check of [...watching]) check();
}

/** The targets with no newer decision than `order`. */
export function stillStanding<T extends ThreadTarget>(
  order: number,
  targets: readonly T[],
): T[] {
  return targets.filter(
    (target) => (decidedAt.get(holdOf(target)) ?? 0) <= order,
  );
}

/**
 * Calls `onNone` once, when a later decision leaves none of `targets` standing.
 * It does not answer for the decisions already recorded: ask `stillStanding`.
 */
export function whenNoneStands(
  order: number,
  targets: readonly ThreadTarget[],
  onNone: () => void,
): void {
  const check = () => {
    if (stillStanding(order, targets).length > 0) return;
    watching.delete(check);
    onNone();
  };
  watching.add(check);
}
