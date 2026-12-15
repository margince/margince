// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { formatSpan } from "../../format/now";
import type { Locale, Translator } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { recordRoute } from "../../lib/entity";
import type { HomeMark, RowWords } from "../../lib/homedealrow";
import { foldKey, whenText } from "../../lib/homedealrow";
import { routeHash } from "../../lib/router";

export type HomeLeadRow = components["schemas"]["HomeLeadRow"];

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

/** Leads fold together only when their rows read the same and carry the same
 *  state, lateness and owner flag, so a fold never hides a different timer. */
export function leadFoldKey(row: HomeLeadRow, t: Translator): string {
  const late = row.reply?.state === "breached";
  return foldKey(
    row.state,
    late,
    row.unassigned ?? false,
    leadSentence(row, t),
    leadSourceText(row, t),
  );
}

/** Whether the first reply is overdue at `now`. */
export function replyOverdue(row: HomeLeadRow, now: number): boolean {
  return row.reply ? Date.parse(row.reply.sla_deadline_at) < now : false;
}

/**
 * The reply timer: "42m left" before the deadline and "overdue by 1m" after
 * it, counted from `sla_deadline_at` as the server sent it. The span is the
 * shared countdown, in whole minutes under an hour.
 */
export function replyTimerText(
  reply: NonNullable<HomeLeadRow["reply"]>,
  now: number,
  t: Translator,
  locale: Locale,
): string {
  const gap = Date.parse(reply.sla_deadline_at) - now;
  const span = formatSpan(Math.abs(gap), t, locale, { wholeMinutes: true });
  return t(gap < 0 ? "home.lead.overdue" : "home.lead.left", { span });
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

const FROM_CHANNEL: Record<string, MessageKey> = {
  api: "home.lead.from.api",
  automation: "home.lead.from.automation",
  capture: "home.lead.from.capture",
  import: "home.lead.from.import",
  manual: "home.lead.from.manual",
  webform: "home.lead.from.webform",
};

export function leadFromText(row: HomeLeadRow, t: Translator): string {
  if (row.source.origin) {
    return t("home.lead.fromOrigin", { origin: row.source.origin });
  }
  return t(FROM_CHANNEL[row.source.channel] ?? "home.lead.from.other");
}

/** What the due column shows: the reply timer, else the day of the next attempt. */
export function leadDueText(
  row: HomeLeadRow,
  words: RowWords,
): string | undefined {
  if (row.state === "reply_due" && row.reply) {
    return replyTimerText(row.reply, words.now, words.t, words.locale);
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

/** The rows in Home's order, by the rank the server gave them. */
export function leadsInHomeOrder(rows: readonly HomeLeadRow[]): HomeLeadRow[] {
  return [...rows].sort((a, b) => a.rank - b.rank);
}

/**
 * The time each lead takes in a queue ordered by deadline. A lead never moves
 * ahead of the lead above it on Home, so the drawer shows leads as Home does.
 */
export function leadQueueTimes(
  rows: readonly HomeLeadRow[],
): Map<string, string | undefined> {
  const times = new Map<string, string | undefined>();
  let floor = Number.NEGATIVE_INFINITY;
  for (const row of leadsInHomeOrder(rows)) {
    const at = leadQueueAt(row);
    if (!at) {
      times.set(row.id, undefined);
      continue;
    }
    floor = Math.max(floor, Date.parse(at));
    times.set(row.id, new Date(floor).toISOString());
  }
  return times;
}
