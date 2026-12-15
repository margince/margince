// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The call outcomes this seller recorded today and may still take back. The
// server keeps the undo receipt on the call. This browser keeps only the call's
// id and the words that name it in the list.

import { calendarDay } from "../../format/calendarday";
import { useNow } from "../../format/now";
import { seatStore } from "../../lib/seatstore";
import { useViewerId } from "../../lib/session";
import { STORAGE_KEYS } from "../../lib/storage";
import { useViewerZone } from "../../lib/viewerzone";
import type { CallOutcome, OutcomeItem } from "./home.outcome.write";

/** A call's outcome, or a mail that left. A sent mail cannot be taken back. */
export type LoggedKind = CallOutcome | "sent";

/** One recorded outcome, as the list names it. */
export type LoggedOutcome = Readonly<{
  call_id: string;
  item_kind: OutcomeItem["kind"];
  item_id: string;
  item_name: string;
  outcome: LoggedKind;
  at: string;
  /** The deal a lead became. Such an outcome has no Undo, only this link. */
  opened_deal_id?: string;
  /** What the answer said about the next try, kept to show on the newest line. */
  attempts?: number;
  next_at?: string;
  next_has_time?: boolean;
  propose_email?: boolean;
  window_missed?: boolean;
}>;

type Kept = Readonly<{ seat: string; entries: readonly LoggedOutcome[] }>;

const store = seatStore(STORAGE_KEYS.homeCallOutcomes, parseKept);

function isEntry(value: unknown): value is LoggedOutcome {
  if (typeof value !== "object" || value === null) return false;
  const v = value as Record<string, unknown>;
  return (
    typeof v.call_id === "string" &&
    (v.item_kind === "deal" || v.item_kind === "lead") &&
    typeof v.item_id === "string" &&
    typeof v.item_name === "string" &&
    typeof v.outcome === "string" &&
    typeof v.at === "string"
  );
}

// An entry kept before leads had outcomes names a deal in deal_id and deal_name.
function current(value: unknown): unknown {
  if (typeof value !== "object" || value === null) return value;
  const { deal_id, deal_name, ...rest } = value as Record<string, unknown>;
  return deal_id === undefined
    ? value
    : { ...rest, item_kind: "deal", item_id: deal_id, item_name: deal_name };
}

function parseKept(value: unknown): Kept | null {
  if (typeof value !== "object" || value === null) return null;
  const { seat, entries } = value as Record<string, unknown>;
  if (typeof seat !== "string" || !Array.isArray(entries)) return null;
  return { seat, entries: entries.map(current).filter(isEntry) };
}

/** The entries kept for `seat`, newest first, of the day `now` falls on in `zone`. */
export function loggedToday(
  seat: string | undefined,
  zone: string,
  now: number,
): readonly LoggedOutcome[] {
  const kept = store.read(seat);
  if (!kept) return [];
  const today = calendarDay(new Date(now), zone);
  return kept.entries
    .filter((entry) => calendarDay(new Date(entry.at), zone) === today)
    .sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
}

function keep(seat: string, entries: readonly LoggedOutcome[]) {
  store.write(seat, { entries });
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
  // Reading the store subscribes this render to every write of the list.
  const kept = store.useValue();
  const now = useNow(60_000);
  return kept ? loggedToday(seat, zone, now) : [];
}
