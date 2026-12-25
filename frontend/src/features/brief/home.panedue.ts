// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { WorkDue } from "../../components/workdetail";
import { taskDueZone } from "../../format/calendarday";
import { calendarDaysBetween, formatNumber } from "../../format/format";
import { translatePlural } from "../../i18n";
import {
  dueText,
  type RowWords,
  readersOwn,
  whenText,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import type { TimeWords } from "../../lib/worktime";
import { type HomeLeadRow, leadDueText, leadQueueAt } from "./homeleadrow";

// A date without a time is the company's day, as the row beside the pane reads it.
const inDueZone = (words: TimeWords, hasTime: boolean): RowWords => ({
  ...words,
  zone: taskDueZone(hasTime, words.zone, words.companyZone),
});

/** A passed day says by how many days, counted in the zone the date is drawn in. */
function withDaysLate(
  text: string,
  at: string,
  { locale, zone, now }: RowWords,
): string {
  const days = calendarDaysBetween(new Date(at), new Date(now), zone);
  return days > 0
    ? `${text} · ${translatePlural(locale, "co.next.daysLate", days, {
        days: formatNumber(days, locale),
      })}`
    : text;
}

/** The deal's deadline over its words. Margince's own check is never late. */
export function dealDue(row: HomeDealRow, all: TimeWords): WorkDue | undefined {
  if (!row.due) return undefined;
  const words = inDueZone(all, row.due.has_time);
  const text = dueText(row, words);
  if (!text) return undefined;
  const passed =
    row.due.owner !== "margince" && Date.parse(row.due.at) < words.now;
  return {
    text:
      passed && !row.due.window_passed
        ? withDaysLate(text, row.due.at, words)
        : text,
    late: passed && readersOwn(row),
  };
}

/** The clock of the first reply, where the lead has one running. */
export function replyTarget(
  lead: HomeLeadRow,
  words: TimeWords,
): string | undefined {
  const at = leadQueueAt(lead);
  return at && at !== lead.next_attempt?.at
    ? leadDueText(lead, words)
    : undefined;
}

/** When the lead's follow-up task is due. */
export function attemptDue(
  { next_attempt: attempt }: HomeLeadRow,
  all: TimeWords,
): WorkDue | undefined {
  if (!attempt?.at) return undefined;
  const words = inDueZone(all, attempt.has_time);
  const when = whenText(attempt.at, attempt.has_time, words);
  const due = words.t("home.due.task", { when });
  const late = Date.parse(attempt.at) < words.now;
  return { text: late ? withDaysLate(due, attempt.at, words) : due, late };
}
