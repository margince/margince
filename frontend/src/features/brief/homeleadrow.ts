// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { formatNumber } from "../../format/format";
import { formatSpan } from "../../format/now";
import type { Locale, PluralTranslator, Translator } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { recordRoute } from "../../lib/entity";
import type { DealWords, HomeMark, RowWords } from "../../lib/homedealrow";
import { whenText } from "../../lib/homedealrow";
import { valueFor } from "../../lib/labelfor";
import {
  allowsReplyClock,
  isLeadNotice,
  leadAssessment,
  missingAssessment,
  nonBuyer,
} from "../../lib/leadassessment";
import { reviewCopy, reviewDates } from "../../lib/reviewcopy";
import { routeHash } from "../../lib/router";
import { shippedLabel } from "../../lib/shippedlabels";

export type HomeLeadRow = components["schemas"]["HomeLeadRow"];

/**
 * The lead's main step as every surface names and opens it. An automatic reply
 * or a bounce is no one to write back to, so its mail step opens the lead.
 */
export function leadActionKind(
  row: HomeLeadRow,
): HomeLeadRow["action"]["kind"] {
  return nonBuyer(row) || isLeadNotice(row) ? "open_lead" : row.action.kind;
}

/** Where the lead opens. */
export function leadHref(row: Pick<HomeLeadRow, "id">): string {
  const route = recordRoute("lead", row.id);
  return route ? routeHash(route) : "";
}

function replyClock(row: HomeLeadRow) {
  return row.state === "reply_due" && allowsReplyClock(row)
    ? row.reply
    : undefined;
}

/** The colour of the row's mark: a late first reply is the loudest. */
export function leadMark(row: HomeLeadRow): HomeMark {
  if (replyClock(row)?.state === "breached") return "act_now";
  return row.state === "attempt_due" && row.next_attempt
    ? "scheduled"
    : "review";
}

/** Whether the first reply is overdue at `now`. */
export function replyOverdue(row: HomeLeadRow, now: number): boolean {
  const reply = replyClock(row);
  return reply ? Date.parse(reply.sla_deadline_at) < now : false;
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

export function leadOpenLabel(row: HomeLeadRow, t: Translator) {
  return t(
    row.last_inbound_id || row.state === "reply_due"
      ? "daily.priority.inquiry"
      : "notifications.action.openLead",
  );
}

export function leadSentence(
  row: HomeLeadRow,
  t: Translator,
  locale: Locale,
): string {
  const { said, plain } = leadWords(row, t, locale);
  return said ?? plain ?? "";
}

/** The same sentence, by whether Margince says it or nothing is known yet. */
export function leadWords(
  row: HomeLeadRow,
  t: Translator,
  locale: Locale,
): DealWords {
  const why = reviewCopy(row.assessment_reason);
  const reason = why ? (leadAssessment(row, t)?.driver ?? why) : undefined;
  const task = row.state === "attempt_due" && attemptWords(row.next_attempt);
  if (task) return task;
  if (reason) return { said: reviewDates(reason, locale) };
  if (row.assessment_reason?.trim() && allowsReplyClock(row)) {
    const step = leadContactStep(row, row.name, t);
    if (step) return { said: step, step: true };
  }
  return leadStateWords(row, t);
}

/** Whether the lead's only assessment is that there is none yet. */
export function unassessed(
  row: Pick<HomeLeadRow, "assessment_reason" | "assessment_status">,
): boolean {
  return (
    !reviewCopy(row.assessment_reason) &&
    (row.assessment_status ?? "review") === "review"
  );
}

function leadStateWords(row: HomeLeadRow, t: Translator): DealWords {
  const assessment = allowsReplyClock(row) ? undefined : leadAssessment(row, t);
  if (assessment)
    return unassessed(row)
      ? { plain: assessment.driver }
      : { said: assessment.driver };
  if (row.state === "attempt_due" && !row.next_attempt)
    return { plain: t("lead.assessment.reviewWhy") };
  return { said: t(`home.lead.sentence.${row.state}` as MessageKey) };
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
  if (!row.source.origin) return word;
  const origin = shippedLabel(
    { label: row.source.origin, label_key: row.source.origin_label_key },
    t,
  );
  return origin === word ? word : `${word} · ${origin}`;
}

/** What the due column shows: the reply timer, else the day of the next attempt. */
export function leadDueText(
  row: HomeLeadRow,
  words: RowWords,
): string | undefined {
  const reply = replyClock(row);
  if (reply) {
    return replyTimerText(reply, words.now, words.t, words.locale);
  }
  const attempt = row.next_attempt;
  if (!attempt?.at) return undefined;
  return whenText(attempt.at, attempt.has_time, words);
}

/** The deadline the drawer's queue orders this lead by. */
export function leadQueueAt(row: HomeLeadRow): string | undefined {
  return replyClock(row)?.sla_deadline_at ?? row.next_attempt?.at ?? undefined;
}

/** The rows in Home's order, by the rank the server gave them. */
export function leadsInHomeOrder(rows: readonly HomeLeadRow[]): HomeLeadRow[] {
  return [...rows].sort((a, b) => a.rank - b.rank);
}

export function foldedLeadText(
  folded: components["schemas"]["HomeLeadsFolded"],
  words: RowWords & { plural: PluralTranslator },
) {
  const count = formatNumber(folded.count, words.locale);
  const next = folded.next_due_at;
  const later = next
    ? words.plural("home.leads.later", folded.count, {
        count,
        when: whenText(next, folded.next_due_has_time ?? true, words),
      })
    : words.plural("home.leads.laterUndated", folded.count, { count });
  const rows = folded.entries;
  if (!rows || rows.length !== folded.count) return later;
  const missing = rows.filter(missingAssessment).length;
  const outside = rows.filter(nonBuyer).length;
  return [
    next || missing + outside < folded.count ? later : undefined,
    missing
      ? words.plural("daily.leads.missingCount", missing, {
          count: formatNumber(missing, words.locale),
        })
      : undefined,
    outside
      ? words.plural("daily.leads.outsideCount", outside, {
          count: formatNumber(outside, words.locale),
        })
      : undefined,
  ]
    .filter(Boolean)
    .join(" · ");
}

export function attemptWords(
  attempt: HomeLeadRow["next_attempt"],
): DealWords | undefined {
  const subject = attempt?.subject?.trim();
  if (subject)
    return { said: attempt?.instructions?.trim() || subject, step: true };
}

export function leadContactStep(row: HomeLeadRow, name: string, t: Translator) {
  const kind = leadActionKind(row);
  if (kind === "call") return t("home.action.call", { name });
  if (kind === "email")
    return t(
      row.state === "reply_due" ? "home.action.replyLead" : "home.action.email",
      { name },
    );
}

export function leadExcerpt(row?: HomeLeadRow) {
  if (
    row &&
    missingAssessment(row) &&
    allowsReplyClock(row) &&
    row.state !== "attempt_due"
  )
    return row.last_inbound_id;
}

const previewLabels = {
  meeting: "daily.leads.meeting",
  task: "daily.leads.task",
  inquiry: "daily.leads.inquiry",
} as const;

export function quietLeadWords(
  row: components["schemas"]["HomeQuietLead"],
  assessment: ReturnType<typeof leadAssessment>,
  t: Translator,
  locale: Locale,
): DealWords {
  const shared = row.shared_email_at;
  const basis =
    row.preview_basis && row.preview_basis !== "shared"
      ? valueFor(previewLabels, row.preview_basis, undefined)
      : undefined;
  const reason = reviewCopy(row.assessment_reason);
  const explanation = reason
    ? reviewDates(assessment?.driver ?? reason, locale)
    : shared
      ? t("daily.leads.recipient")
      : basis
        ? t(basis)
        : (assessment?.driver ?? t("lead.assessment.reviewWhy"));
  return unassessed(row) && !shared && !basis
    ? { plain: explanation }
    : { said: explanation };
}
