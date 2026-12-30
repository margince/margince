// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryClient } from "@tanstack/react-query";

export const AI_ACTIVITY_KEY = ["me", "ai-activity"] as const;

// A count and not a flag: two presses are two waits, and the second one starts
// the clock of the feed again.
let starts = 0;
const startListeners = new Set<() => void>();

/** How many durable AI runs this tab has started. */
export function aiRunStarts(): number {
  return starts;
}

export function subscribeToAiRunStarts(onChange: () => void): () => void {
  startListeners.add(onChange);
  return () => {
    startListeners.delete(onChange);
  };
}

/**
 * Report that this tab just started a durable run, so the feed watches for it.
 *
 * It is for a request that answers 202 and holds no model call open, such as a
 * website read. The run reaches the feed later, through the outbox. The read
 * here only finds a run that was already going when the request joined it.
 */
export function watchStartedAiRun(client: QueryClient): void {
  starts += 1;
  for (const listener of startListeners) {
    listener();
  }
  void client.refetchQueries({ queryKey: AI_ACTIVITY_KEY });
}
