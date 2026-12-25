// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { WorkDue } from "../../components/workdetail";
import { taskDueZone } from "../../format/calendarday";
import { calendarDaysBetween, formatNumber } from "../../format/format";
import { translatePlural } from "../../i18n";
import { dueText, type RowWords, whenText } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { dealLate } from "../../lib/worktime";
import { type HomeLeadRow, leadDueText, leadQueueAt } from "./homeleadrow";

/** A passed day says by how many days, counted in the zone the date is drawn in. */
function withDaysLate(
  text: string,
  at: string,
  hasTime: boolean,
  { locale, zone, companyZone, now }: RowWords,
): string {
  const days = calendarDaysBetween(
    new Date(at),
    new Date(now),
    taskDueZone(hasTime, zone, companyZone),
  );
  return days > 0
    ? `${text} · ${translatePlural(locale, "co.next.daysLate", days, {
        days: formatNumber(days, locale),
      })}`
    : text;
}

/** The deal's deadline over its words. Margince's own check is never late. */
export function dealDue(
  row: HomeDealRow,
  words: RowWords,
): WorkDue | undefined {
  const { due } = row;
  const text = dueText(row, words);
  if (!due || !text) return undefined;
  const passed = due.owner !== "margince" && Date.parse(due.at) < words.now;
  return {
    text:
      passed && !due.window_passed
        ? withDaysLate(text, due.at, due.has_time, words)
        : text,
    late: dealLate(row, words.now),
  };
}

/** The clock of the first reply, where the lead has one running. */
export function replyTarget(
  lead: HomeLeadRow,
  words: RowWords,
): string | undefined {
  const at = leadQueueAt(lead);
  return at && at !== lead.next_attempt?.at
    ? leadDueText(lead, words)
    : undefined;
}

/** When the lead's follow-up task is due. */
export function attemptDue(
  { next_attempt: attempt }: HomeLeadRow,
  words: RowWords,
): WorkDue | undefined {
  if (!attempt?.at) return undefined;
  const { at, has_time: hasTime } = attempt;
  const due = words.t("home.due.task", { when: whenText(at, hasTime, words) });
  const late = Date.parse(at) < words.now;
  return { text: late ? withDaysLate(due, at, hasTime, words) : due, late };
}
