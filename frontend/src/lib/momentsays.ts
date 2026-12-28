// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import type { FocusSays, FocusStep } from "../design-system/focuscard";
import { valueFor } from "./labelfor";

type ContactMoment = components["schemas"]["ContactMoment"];
type ContactMomentRule = components["schemas"]["ContactMomentRule"];

// What the headline of each rung is. Only a meeting to prepare for names an
// act; every other rung states what the records show.
const MOMENT_SAYS: Readonly<Record<ContactMomentRule, FocusSays>> = {
  privacy_notice_due: "fact",
  meeting_prep: "suggestion",
  re_engaged: "fact",
  job_change: "fact",
  overdue_promise: "fact",
  gone_quiet: "fact",
  awaiting_reply: "fact",
  open_promise: "fact",
  public_signal: "fact",
  missing_next_step: "fact",
  thin_relationship: "fact",
  nothing_needed: "fact",
};

/** What the moment's headline is, on the contact and the company card. */
export function momentSays(
  moment: Pick<ContactMoment, "rule" | "may_be_done">,
): FocusSays {
  // "This may be done" is a fact about a mail, whatever rung asks it.
  return moment.may_be_done
    ? "fact"
    : valueFor(MOMENT_SAYS, moment.rule, "fact");
}

// A promise's reason holds its due day, or the promise itself once the
// headline asks whether it is done.
const REASON_TO_ACT_ON: ReadonlySet<ContactMomentRule> = new Set([
  "overdue_promise",
  "open_promise",
]);

/** Where the moment's reason goes: under the step when the reader acts on it,
 *  else behind the Breakdown. */
export function momentReason(
  moment: Pick<ContactMoment, "rule">,
  reason: string | undefined,
): Pick<FocusStep, "sub" | "why"> {
  return REASON_TO_ACT_ON.has(moment.rule) ? { sub: reason } : { why: reason };
}
