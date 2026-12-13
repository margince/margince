// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The call outcomes this seller recorded today and may still take back. The
// server keeps the undo receipt on the logged call, so this browser keeps only
// the call's id and the words that name it in the list.

import { useSyncExternalStore } from "react";
import { calendarDay } from "../../format/calendarday";
import { useViewerId } from "../../lib/session";
import {
  readStored,
  readStoredJson,
  STORAGE_KEYS,
  watchStored,
  writeStored,
} from "../../lib/storage";
import { useViewerZone } from "../../lib/viewerzone";
import type { CallOutcome } from "./home.outcome.write";

const KEY = STORAGE_KEYS.homeCallOutcomes;

/** One recorded outcome, as the list names it. */
export type LoggedOutcome = Readonly<{
  call_id: string;
  deal_id: string;
  deal_name: string;
  outcome: CallOutcome;
  at: string;
  /** What the answer said about the next try, kept to show on the newest line. */
  attempts?: number;
  next_at?: string;
  next_has_time?: boolean;
  propose_email?: boolean;
  window_missed?: boolean;
}>;

type Kept = Readonly<{ seat: string; entries: readonly LoggedOutcome[] }>;

const watch = (changed: () => void) => watchStored(KEY, changed);
const snapshot = () => readStored(KEY);

function isEntry(value: unknown): value is LoggedOutcome {
  if (typeof value !== "object" || value === null) return false;
  const v = value as Record<string, unknown>;
  return (
    typeof v.call_id === "string" &&
    typeof v.deal_id === "string" &&
    typeof v.deal_name === "string" &&
    typeof v.outcome === "string" &&
    typeof v.at === "string"
  );
}

function parseKept(value: unknown): Kept | null {
  if (typeof value !== "object" || value === null) return null;
  const { seat, entries } = value as Record<string, unknown>;
  if (typeof seat !== "string" || !Array.isArray(entries)) return null;
  return { seat, entries: entries.filter(isEntry) };
}

/** The entries kept for `seat`, newest first, of the day `now` falls on in `zone`. */
export function loggedToday(
  seat: string | undefined,
  zone: string,
  now: number,
): readonly LoggedOutcome[] {
  const kept = readStoredJson(KEY, parseKept);
  if (!kept || seat === undefined || kept.seat !== seat) return [];
  const today = calendarDay(new Date(now), zone);
  return kept.entries
    .filter((entry) => calendarDay(new Date(entry.at), zone) === today)
    .sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
}

function keep(seat: string, entries: readonly LoggedOutcome[]) {
  writeStored(KEY, JSON.stringify({ seat, entries }));
}

/** Adds an outcome to the seat's day. A list kept for another seat is replaced. */
export function rememberOutcome(
  seat: string | undefined,
  zone: string,
  entry: LoggedOutcome,
): void {
  if (seat === undefined) return;
  const now = Date.parse(entry.at);
  keep(seat, [...loggedToday(seat, zone, now), entry]);
}

/** Takes an outcome off the day's list, once it is taken back. */
export function forgetOutcome(
  seat: string | undefined,
  zone: string,
  callId: string,
): void {
  if (seat === undefined) return;
  const now = Date.now();
  keep(
    seat,
    loggedToday(seat, zone, now).filter((entry) => entry.call_id !== callId),
  );
}

/** Today's outcomes of the signed-in seat, newest first. */
export function useLoggedOutcomes(): readonly LoggedOutcome[] {
  const seat = useViewerId();
  const zone = useViewerZone();
  const raw = useSyncExternalStore(watch, snapshot, snapshot);
  return raw === null ? [] : loggedToday(seat, zone, Date.now());
}
