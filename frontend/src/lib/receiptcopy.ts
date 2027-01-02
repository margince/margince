// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  summaryFieldsLine,
  summarySentence,
} from "../design-system/approvalsummary";
import { middayInstant } from "../format/calendarday";
import { formatDate, formatNumber } from "../format/format";
import type { Locale, Translator } from "../i18n";
import { pluralKey } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { summaryWords } from "./approvalpreviewfields";
import type { Receipt } from "./handled";
import { lineSentence } from "./magiccopy";
import { magicByKey } from "./magickeys";

// A close date the nightly verdict read from the customer's words. It is no
// estimate, so it carries neither the estimate's wording nor its basis.
const VERDICT_DATE = "deal_close_date";

// Actors that are no part of Margince: a colleague, or an agent someone connected.
const OUTSIDE = new Set([
  "magic.by.member",
  "magic.by.colleague",
  "magic.by.agent",
]);

/**
 * Who did it, for a list of changes: Margince for any of its own jobs, else the
 * member or agent. Undefined on a response that names no actor.
 */
export function receiptActor(
  receipt: Receipt,
  t: Translator,
): string | undefined {
  const label = receipt.actor?.label;
  if (!label) return undefined;
  const key = OUTSIDE.has(label.key) ? magicByKey(label.key) : null;
  return key ? t(key, label.values) : t("magic.by.system");
}

export function receiptSummary(
  receipt: Receipt,
  t: Translator,
  locale: Locale,
  zone: string,
): string {
  if (receipt.completed_change && !receipt.summary) {
    return completedChangeSummary(receipt.completed_change, t, locale);
  }
  if (isMissedEstimate(receipt)) return t("home.receipt.dateMissed");
  const change = receipt.close_date_change;
  if (!change) {
    const fields = summaryFieldsLine(receipt.summary_parts, summaryWords(t));
    return [summarySentence(receipt), fields].filter(Boolean).join(" — ");
  }
  const summary = change.date_changed
    ? t(dateSummaryKey(receipt), {
        before: change.before
          ? formatDate(middayInstant(change.before, zone), locale, zone)
          : t("home.receipt.undated"),
        after: change.after
          ? formatDate(middayInstant(change.after, zone), locale, zone)
          : t("home.receipt.undated"),
      })
    : t("home.receipt.confidence");
  return [
    summary,
    change.date_changed && change.forecast_changed
      ? t("home.receipt.forecast")
      : undefined,
  ]
    .filter(Boolean)
    .join(" · ");
}

// The sweep's question about a missed estimate moves no field, so it is the one
// close-date correction that arrives without values.
function isMissedEstimate(receipt: Receipt): boolean {
  return (
    receipt.source === "correction" &&
    receipt.kind === "close_date_correction" &&
    !receipt.close_date_change
  );
}

function dateSummaryKey(receipt: Receipt): MessageKey {
  const reversed = receipt.review?.reversed || receipt.undo?.reversed;
  if (receipt.kind === VERDICT_DATE) {
    if (reversed) return "home.receipt.verdictDateReverted";
    if (receipt.review?.can_accept === false)
      return "home.receipt.previousDate";
    return receipt.customer_quote
      ? "home.receipt.verdictDate"
      : "home.receipt.date";
  }
  if (reversed) return "home.receipt.dateReverted";
  return receipt.review?.accepted
    ? "home.receipt.date"
    : "home.receipt.dateUnconfirmed";
}

export function receiptBasis(
  receipt: Receipt,
  t: Translator,
  locale: Locale,
): string | null {
  const change = receipt.close_date_change;
  if (
    !change?.date_changed ||
    receipt.kind === VERDICT_DATE ||
    receipt.review?.accepted ||
    receipt.review?.reversed ||
    receipt.undo?.reversed
  )
    return null;
  const basis = change.estimate_basis;
  if (!basis) return t("home.receipt.basisUnknown");
  return t(pluralKey(locale, "home.receipt.basis", basis.won_deals), {
    count: formatNumber(basis.won_deals, locale),
    days: formatNumber(basis.median_days_per_stage, locale),
    stages: formatNumber(basis.remaining_stages, locale),
  });
}

/**
 * What changed, without why. A close-date change is worded here from its
 * values; any other uses the server's headline, and the summary from an older
 * server that sends none.
 */
export function receiptHeadline(
  receipt: Receipt,
  t: Translator,
  locale: Locale,
  zone: string,
): string {
  if (
    receipt.close_date_change ||
    isMissedEstimate(receipt) ||
    !receipt.headline
  ) {
    return receiptSummary(receipt, t, locale, zone);
  }
  return receipt.headline;
}

/**
 * The headline of a change shown under its record's own name, without that
 * name again. The server quotes the subject in its sentences (`on "Acme"`,
 * `Moved "Acme" from …`), so the quoted name and the `on` that leads it drop.
 */
export function headlineUnder(
  receipt: Receipt,
  t: Translator,
  locale: Locale,
  zone: string,
): string {
  const headline = receiptHeadline(receipt, t, locale, zone);
  const label = receipt.subject?.label;
  if (!label) return headline;
  const quoted = `"${label}"`;
  const bare = headline.replace(` on ${quoted}`, "");
  return bare === headline ? headline.replace(` ${quoted}`, "") : bare;
}

/**
 * Why Margince made the change, as recorded when it acted. A close-date
 * estimate without one names its sales history instead. Null when the server
 * sent no reason this reader may read; the caller says so in words.
 */
export function receiptReason(
  receipt: Receipt,
  t: Translator,
  locale: Locale,
): string | null {
  return receipt.reason ?? receiptBasis(receipt, t, locale);
}

function completedChangeSummary(
  line: NonNullable<Receipt["completed_change"]>,
  t: Translator,
  locale: Locale,
): string {
  const count = line.count ?? 1;
  const group = count > 1 || line.count_is_floor === true;
  const counted = group
    ? t(
        pluralKey(
          locale,
          line.count_is_floor ? "magic.aboutCountAtLeast" : "magic.aboutCount",
          count,
        ),
        { count: formatNumber(count, locale) },
      )
    : null;
  return [lineSentence(line, t), counted].filter(Boolean).join(" — ");
}
