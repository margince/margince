// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the outcome panel sends: the entry the seller made, the moment it names
// and the buyer window the row carries.

import type { components } from "../../api/schema";
import { dueInstant } from "../../format/calendarday";

type RecordRequest = components["schemas"]["RecordCallOutcomeRequest"];
export type CallOutcome = RecordRequest["outcome"];
export type CallOutcomeResult = components["schemas"]["CallOutcomeResult"];

/** What the seller entered: the outcome and the part of the body it needs. */
export type OutcomeEntry = Readonly<
  Omit<RecordRequest, "item" | "task_id"> & { dealId: string }
>;

/** The outcomes a call can end with, in the order the panel offers them. */
export const UNREACHED = ["no_answer", "voicemail"] as const;
export const REACHED = [
  "meeting_booked",
  "follow_up_set",
  "not_interested",
] as const satisfies readonly CallOutcome[];

/**
 * The moment a day and a clock time name, or a day alone. A day alone is due at
 * its end, which the write reads as a day. Null when the day or the time is not
 * one the seller entered.
 */
export function agreedMoment(
  day: string,
  time: string,
  zone: string,
): Pick<RecordRequest, "at" | "at_has_time"> | null {
  if (day === "") return null;
  try {
    return { at: dueInstant(day, zone, time), at_has_time: time !== "" };
  } catch {
    return null;
  }
}

/** The buyer's window the row names: a time the buyer asked for, as an instant. */
export function buyerWindowOf(
  due: { at: string; has_time: boolean; owner?: string } | null | undefined,
): string | undefined {
  return due?.owner === "buyer" && due.has_time ? due.at : undefined;
}
