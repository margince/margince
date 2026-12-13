// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { PluralTranslator, Translator } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { recordRoute } from "../../lib/entity";
import type { HomeMark, RowWords } from "../../lib/homedealrow";
import { whenText } from "../../lib/homedealrow";
import { routeHash } from "../../lib/router";

export type HomeLeadRow = components["schemas"]["HomeLeadRow"];

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/** Where the lead opens. */
export function leadHref(row: Pick<HomeLeadRow, "id">): string {
  const route = recordRoute("lead", row.id);
  return route ? routeHash(route) : "";
}

/** The colour of the row's mark: a late first reply is the loudest. */
export function leadMark(row: HomeLeadRow): HomeMark {
  if (row.reply?.state === "breached") return "act_now";
  return row.state === "attempt_due" ? "scheduled" : "review";
}

/** Whether the first reply is overdue at `now`. */
export function replyOverdue(row: HomeLeadRow, now: number): boolean {
  return row.reply ? Date.parse(row.reply.sla_deadline_at) < now : false;
}

/**
 * The reply timer: "42 min left" before the deadline and "overdue by 1 min"
 * after it, counted from `sla_deadline_at` as the server sent it.
 */
export function replyTimerText(
  reply: NonNullable<HomeLeadRow["reply"]>,
  now: number,
  plural: PluralTranslator,
): string {
  const gap = Date.parse(reply.sla_deadline_at) - now;
  const late = gap < 0;
  const size = Math.abs(gap);
  // A reply due in under a minute still reads as one minute, not zero.
  const minutes = Math.max(1, Math.floor(size / MINUTE));
  const [unit, count] =
    size >= DAY
      ? (["days", Math.floor(size / DAY)] as const)
      : size >= HOUR
        ? (["hours", Math.floor(size / HOUR)] as const)
        : (["minutes", minutes] as const);
  const base = `home.lead.${late ? "overdue" : "left"}.${unit}` as const;
  return plural(base, count, { count: String(count) });
}

/** The row's one sentence, from its state, or the task the lead waits on. */
export function leadSentence(row: HomeLeadRow, t: Translator): string {
  if (row.state === "attempt_due" && row.next_attempt?.subject) {
    return row.next_attempt.subject;
  }
  return t(`home.lead.sentence.${row.state}` as MessageKey);
}

const CHANNELS = new Set([
  "api",
  "automation",
  "capture",
  "import",
  "manual",
  "webform",
]);

/** The source line: how the lead arrived, and its origin when one is set. */
export function leadSourceText(row: HomeLeadRow, t: Translator): string {
  const channel = CHANNELS.has(row.source.channel)
    ? row.source.channel
    : "other";
  const word = t(`home.lead.source.${channel}` as MessageKey);
  return row.source.origin ? `${word} · ${row.source.origin}` : word;
}

/** What the due column shows: the reply timer, else the day of the next attempt. */
export function leadDueText(
  row: HomeLeadRow,
  words: RowWords,
  plural: PluralTranslator,
): string | undefined {
  if (row.state === "reply_due" && row.reply) {
    return replyTimerText(row.reply, words.now, plural);
  }
  const attempt = row.next_attempt;
  if (!attempt?.at) return undefined;
  return whenText(attempt.at, attempt.has_time, words);
}

/** The deadline the drawer's queue orders this lead by. */
export function leadQueueAt(row: HomeLeadRow): string | undefined {
  if (row.state === "reply_due" && row.reply) return row.reply.sla_deadline_at;
  return row.next_attempt?.at ?? undefined;
}
