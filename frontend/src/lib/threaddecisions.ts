// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

// What this tab's reader last decided about each thread. A message can offer to
// keep a thread private long after the decision it reports. The offer ends only
// when the newest decision is a share. After a keep it must stay: two writes at
// once can land in either order, so an older share may still have opened the
// thread. Decisions made in another tab are not seen.

type ThreadTarget = components["schemas"]["ThreadAudienceTarget"];

let latest = 0;
const newest = new Map<string, Readonly<{ order: number; share: boolean }>>();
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
  share: boolean,
  targets: readonly ThreadTarget[],
): void {
  for (const target of targets) {
    const hold = holdOf(target);
    if (order > (newest.get(hold)?.order ?? 0)) {
      newest.set(hold, { order, share });
    }
  }
  for (const check of [...watching]) check();
}

/** The targets whose newest decision is not a share made after `order`. */
export function notSharedSince<T extends ThreadTarget>(
  order: number,
  targets: readonly T[],
): T[] {
  return targets.filter((target) => {
    const last = newest.get(holdOf(target));
    return last === undefined || !last.share || last.order <= order;
  });
}

/**
 * Calls `onAll` when `notSharedSince` has no target left. Returns what stops
 * the watch.
 */
export function whenAllSharedSince(
  order: number,
  targets: readonly ThreadTarget[],
  onAll: () => void,
): () => void {
  const check = () => {
    if (notSharedSince(order, targets).length === 0) onAll();
  };
  watching.add(check);
  check();
  return () => watching.delete(check);
}
