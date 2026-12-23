// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

// Which threads this tab's reader shared, and in which order. A message can
// offer to keep a thread private long after the decision it reports, and only a
// newer share contradicts it. A newer keep must not end the offer: two writes at
// once can land in either order. The older share may still have opened the
// thread. Shares made in another tab are not seen.

type ThreadTarget = components["schemas"]["ThreadAudienceTarget"];

let latest = 0;
const sharedAt = new Map<string, number>();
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

/** Records that the server carried out decision `order`, a share of `targets`. */
export function recordShare(
  order: number,
  targets: readonly ThreadTarget[],
): void {
  for (const target of targets) {
    const hold = holdOf(target);
    sharedAt.set(hold, Math.max(order, sharedAt.get(hold) ?? 0));
  }
  for (const check of [...watching]) check();
}

/** The targets that no decision after `order` has shared. */
export function notSharedSince<T extends ThreadTarget>(
  order: number,
  targets: readonly T[],
): T[] {
  return targets.filter(
    (target) => (sharedAt.get(holdOf(target)) ?? 0) <= order,
  );
}

/**
 * Calls `onAll` when decisions after `order` have shared every target. Returns
 * what stops the watch.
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
