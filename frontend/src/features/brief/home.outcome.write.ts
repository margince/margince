// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the outcome panel sends: the entry the seller made, the moment it names
// and the buyer window the row carries.

import type { components } from "../../api/schema";
import { dueInstant } from "../../format/calendarday";
import type { HomeDealRow } from "../../lib/homedeals";
import type { HomeLeadRow } from "./homeleadrow";

type RecordRequest = components["schemas"]["RecordCallOutcomeRequest"];
export type CallOutcome = RecordRequest["outcome"];
export type CallOutcomeResult = components["schemas"]["CallOutcomeResult"];

export type OutcomeItem = RecordRequest["item"];

/** What the seller entered: the deal or lead, the outcome and the part of the body it needs. */
export type OutcomeEntry = Readonly<Omit<RecordRequest, "task_id">>;

/** The deal or lead a call was about, with what the panel needs to ask for the rest. */
export type OutcomeTarget = Readonly<{
  item: OutcomeItem;
  name: string;
  /** The company whose other contacts a wrong contact may be moved to. */
  companyId?: string;
  contactId?: string;
  /** When the window the buyer named ends, for a deal. */
  windowEndsAt?: string;
}>;

/** The panel's target for a deal row. */
export function dealTarget(deal: HomeDealRow): OutcomeTarget {
  return {
    item: { kind: "deal", id: deal.id },
    name: deal.name,
    companyId: deal.company?.id,
    contactId: deal.contact?.id,
    windowEndsAt: buyerWindowOf(deal.due),
  };
}

/** The panel's target for a lead row. A lead has no company contacts to move to. */
export function leadTarget(lead: HomeLeadRow): OutcomeTarget {
  return { item: { kind: "lead", id: lead.id }, name: lead.name };
}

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
