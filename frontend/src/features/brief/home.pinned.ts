// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The call or the draft the drawer's panel stays on. It starts with the press on
// the number, or once the draft shows. It ends when an outcome is recorded, the
// mail is sent or the seller leaves. A read of Home that drops or reorders
// the row in between never puts another buyer into the panel.

import { useState } from "react";
import { useNow } from "../../format/now";
import type { HomeDeals } from "../../lib/homedeals";
import { seatStore } from "../../lib/seatstore";
import { useViewerId } from "../../lib/session";
import { STORAGE_KEYS } from "../../lib/storage";
import type { Said } from "../../lib/writtenby";
import { isFullRow } from "./home.model";
import {
  dealTarget,
  leadTarget,
  type OutcomeTarget,
} from "./home.outcome.write";
import type { QueueEntry } from "./home.queue";

/** A row that names a buyer, in whatever state Home holds it now. */
export type LiveEntry = RecordEntry | undefined;

type RecordEntry = Extract<QueueEntry, { kind: "deal" | "lead" }>;

/** The buyer and the request the panel is on, as they stood when it began. */
export type Pinned = Readonly<{
  key: string;
  target: OutcomeTarget;
  /** Whom the seller talks to. */
  contact?: string;
  /** What the buyer asked for, in the row's own sentence. */
  said: Said;
  /** The request's mark. Another one on the live row means it was settled. */
  request: string;
}>;

type KeptCall = Pinned & Readonly<{ seat: string; at: string }>;

// A call nobody closed is over after this long, and the queue moves on.
const CALL_HOLDS_MS = 60 * 60_000;

/** What the row asks for. It changes when the request is settled or another one takes its place. */
export function requestOf(entry: RecordEntry): string {
  if (entry.kind === "lead") {
    return [entry.lead.state, entry.lead.action.kind].join(":");
  }
  const { deal } = entry;
  return [
    isFullRow(deal.state) && deal.counts_for_today,
    deal.action?.kind,
    deal.source.ref?.id,
    // Another contact on the deal is another buyer to talk to.
    deal.contact?.id,
  ].join(":");
}

/** The pin for a row as it stands now. */
export function pinnedAt(entry: RecordEntry, said: Said): Pinned {
  return {
    key: entry.key,
    said,
    request: requestOf(entry),
    ...(entry.kind === "deal"
      ? { target: dealTarget(entry.deal), contact: entry.deal.contact?.name }
      : { target: leadTarget(entry.lead), contact: entry.lead.name }),
  };
}

/** The row of a key in Home's read, in whatever state it is now. */
export function liveEntry(data: HomeDeals | undefined, key: string): LiveEntry {
  const deal = data?.deals.find((row) => `deal:${row.id}` === key);
  if (deal) return { key, kind: "deal", deal, at: deal.due?.at };
  const lead = data?.leads.rows.find((row) => `lead:${row.id}` === key);
  return lead && { key, kind: "lead", lead };
}

function isTarget(value: unknown): value is OutcomeTarget {
  if (typeof value !== "object" || value === null) return false;
  const { item, name } = value as Record<string, unknown>;
  if (typeof item !== "object" || item === null) return false;
  const { kind, id } = item as Record<string, unknown>;
  return (
    typeof name === "string" &&
    typeof id === "string" &&
    (kind === "deal" || kind === "lead")
  );
}

// A call kept as a bare string names no writer, so its words keep the voice.
function parseSaid(value: unknown): Said | undefined {
  if (typeof value === "string") return { text: value, voice: true };
  if (typeof value !== "object" || value === null) return undefined;
  const { text, voice, before } = value as Record<string, unknown>;
  if (typeof text !== "string" || typeof voice !== "boolean") return undefined;
  return { text, voice, ...(typeof before === "string" ? { before } : {}) };
}

function parseCall(value: unknown): KeptCall | null {
  if (typeof value !== "object" || value === null) return null;
  const { seat, at, key, said, request, target, contact } = value as Record<
    string,
    unknown
  >;
  const words = parseSaid(said);
  if (
    typeof seat !== "string" ||
    typeof at !== "string" ||
    typeof key !== "string" ||
    !words ||
    typeof request !== "string" ||
    !isTarget(target)
  ) {
    return null;
  }
  return {
    seat,
    at,
    key,
    said: words,
    request,
    target,
    ...(typeof contact === "string" ? { contact } : {}),
  };
}

// Kept in the tab, because a phone may load the page again after the dialler.
const store = seatStore(STORAGE_KEYS.homePinnedCall, parseCall);

export function holdCall(seat: string | undefined, call: Pinned): void {
  store.write(seat, { ...call, at: new Date().toISOString() });
}

export function releaseCall(seat: string | undefined): void {
  store.write(seat, null);
}

/**
 * The call the panel is on. A drawer opened on another row than the one kept
 * from before has left that call.
 */
export function useHeldCall(asked: string | null): Pinned | null {
  const held = store.useValue();
  const now = useNow(60_000);
  const [leftAt] = useState(() =>
    held && asked !== null && asked !== held.key ? held.at : null,
  );
  if (!held || held.at === leftAt) return null;
  return now - Date.parse(held.at) < CALL_HOLDS_MS ? held : null;
}

/** Ends the call when the seller leaves the drawer. */
export function useLeaveCall(): () => void {
  const seat = useViewerId();
  return () => releaseCall(seat);
}
