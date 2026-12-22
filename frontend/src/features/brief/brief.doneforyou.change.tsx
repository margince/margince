// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ReceiptDetail } from "../../components/receiptdetail";
import { ReceiptVerbs } from "../../components/receiptverbs";
import { sameCalendarDay } from "../../format/calendarday";
import {
  formatDateTime,
  formatDayMonth,
  formatTimeOfDay,
} from "../../format/format";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import type { Receipt } from "../../lib/handled";
import { headlineUnder, receiptReason } from "../../lib/receiptcopy";
import { isOpenReceipt } from "../../lib/receiptstate";
import { useViewerZone } from "../../lib/viewerzone";

// The automatic change that closes a deal; the one whose reason is expected.
export const CLOSE_LOST = "deal_close_lost";

/**
 * One change on the deal's line: what moved and when, why, the evidence, and
 * its own Undo. The deal's name stands above it, so the line leaves it out.
 */
export function ChangeRow({
  receipt,
  asOf,
  showHeadline = true,
}: Readonly<{
  showHeadline?: boolean;
  receipt: Receipt;
  asOf: string | undefined;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const reason = changeReason(receipt, t, locale);
  return (
    <li className="brief-done-change" data-state={changeState(receipt)}>
      {showHeadline && (
        <p className="brief-done-what t-voice-story">
          <ChangeWhat receipt={receipt} />
        </p>
      )}
      <time
        className="t-caption brief-done-when"
        dateTime={receipt.occurred_at}
        title={formatDateTime(receipt.occurred_at, locale, zone)}
      >
        {changeWhen(receipt.occurred_at, asOf, locale, zone)}
      </time>
      {reason && <p className="brief-done-reason t-voice-story">{reason}</p>}
      {receipt.customer_quote && (
        <figure className="brief-done-quote">
          <figcaption className="t-caption">
            {t("brief.done.customerWrote")}
          </figcaption>
          <blockquote>{receipt.customer_quote}</blockquote>
        </figure>
      )}
      <div className="brief-done-controls">
        <ReceiptVerbs receipt={receipt} />
        <ReceiptDetail receipt={receipt} />
      </div>
    </li>
  );
}

/** Why Margince made the change. A closure with no reason the reader may read says so. */
export function changeReason(
  receipt: Receipt,
  t: Translator,
  locale: Locale,
): string | null {
  return (
    receiptReason(receipt, t, locale) ??
    (receipt.kind === CLOSE_LOST && receipt.headline
      ? t("brief.done.noReason")
      : null)
  );
}

/** What one change moved. A closure stands under its deal's name, so it says only that. */
export function changeWhat(
  receipt: Receipt,
  t: Translator,
  locale: Locale,
  zone: string,
): string {
  return receipt.kind === CLOSE_LOST && receipt.headline
    ? t("brief.done.markedLost")
    : headlineUnder(receipt, t, locale, zone);
}

/** What one change moved, without the deal it moved it on. */
export function ChangeWhat({
  receipt,
  inline = false,
}: Readonly<{ receipt: Receipt; inline?: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (inline && receipt.kind === CLOSE_LOST && receipt.headline)
    return t("brief.done.markedLostInline");
  const what = changeWhat(receipt, t, locale, zone);
  return inline ? <>· {what}</> : what;
}

// The dot a change wears on the deal's line: it stands, was undone, or a
// later change replaced it.
function changeState(receipt: Receipt): string {
  if (receipt.review?.reversed || receipt.undo?.reversed) return "undone";
  return isOpenReceipt(receipt) ? "open" : "replaced";
}

// The hour for a change from today, the day for an older one: the list spans
// as many days as changes have waited.
export function changeWhen(
  iso: string,
  asOf: string | undefined,
  locale: Locale,
  zone: string,
): string {
  return asOf !== undefined &&
    sameCalendarDay(new Date(iso), new Date(asOf), zone)
    ? formatTimeOfDay(iso, locale, zone)
    : formatDayMonth(iso, locale, zone);
}
