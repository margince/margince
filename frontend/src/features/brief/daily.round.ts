// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useSyncExternalStore } from "react";
import {
  readStored,
  removeStored,
  STORAGE_KEYS,
  watchStored,
  writeStored,
} from "../../lib/storage";
import type { QueueEntry } from "./home.queue";

/** A Focus round as it was set when the reader began it. */
export type RoundStart = Readonly<{ day: string; keys: readonly string[] }>;

const startOf = (value: unknown): RoundStart | null => {
  if (typeof value !== "object" || value === null) return null;
  if (!("day" in value) || !("keys" in value)) return null;
  const { day, keys } = value;
  if (typeof day !== "string" || !Array.isArray(keys)) return null;
  return { day, keys: keys.filter((key) => typeof key === "string") };
};

// A value another build wrote, or one cut short, begins no round.
const parse = (raw: string | null): RoundStart | null => {
  if (raw === null) return null;
  let value: unknown;
  try {
    value = JSON.parse(raw);
  } catch {
    return null;
  }
  return startOf(value);
};

const subscribe = (changed: () => void) =>
  watchStored(STORAGE_KEYS.dailyRound, changed);
const snapshot = () => readStored(STORAGE_KEYS.dailyRound);

/** Begins a round with these rows, in this order. */
export function beginRound(day: string, keys: readonly string[]): void {
  writeStored(STORAGE_KEYS.dailyRound, JSON.stringify({ day, keys }));
}

/** Ends the round, so the next Focus visit begins one from the day's order. */
export function endRound(): void {
  removeStored(STORAGE_KEYS.dailyRound);
}

/** The round begun today on this browser for this seat, or none. */
export function useRoundStart(day: string): RoundStart | null {
  const raw = useSyncExternalStore(subscribe, snapshot, () => null);
  const start = parse(raw);
  return start && start.day === day ? start : null;
}

export type Round = Readonly<{
  /** The round's rows still in the queue, in the order the round began with. */
  rows: readonly QueueEntry[];
  /** How many rows the round began with. */
  total: number;
  /** Rows that left the queue since: done, reassigned or gone. */
  cleared: number | null;
  /** Whether the rows are a begun round rather than today's proposal. */
  begun: boolean;
}>;

/**
 * The Focus rows. A begun round keeps its rows and their order; a row that
 * leaves the queue is cleared and no other row takes its place. Before a round
 * begins, the day's proposal is shown as it stands.
 */
export function focusRound(
  start: RoundStart | null,
  proposal: readonly string[],
  queue: readonly QueueEntry[],
  complete = true,
): Round {
  const keys = start?.keys ?? proposal;
  const byKey = new Map(queue.map((entry) => [entry.key, entry]));
  const rows = keys.flatMap((key) => {
    const entry = byKey.get(key);
    return entry ? [entry] : [];
  });
  return {
    rows,
    total: keys.length,
    cleared: complete ? keys.length - rows.length : null,
    begun: start !== null,
  };
}

/** Opening Focus begins its round from the day's proposal, once. */
export function useBeginRound(
  on: boolean,
  round: Round,
  proposal: readonly string[],
  day: string,
) {
  const begin = on && !round.begun && proposal.length > 0;
  useEffect(() => {
    if (begin) beginRound(day, proposal);
  }, [begin, day, proposal]);
}
