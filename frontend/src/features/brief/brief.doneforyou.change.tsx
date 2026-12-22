// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ReceiptDetail } from "../../components/receiptdetail";
import { ReceiptVerbs } from "../../components/receiptverbs";
import { SaidLine } from "../../components/saidline";
import { sameCalendarDay } from "../../format/calendarday";
import {
  formatDateTime,
  formatDayMonth,
  formatTimeOfDay,
} from "../../format/format";
import { type Locale, useLocale, useT } from "../../i18n";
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
  // A closure is the deal under its linked name, so it says only what
  // happened to it. A closure with no reason the reader may read says so.
  const closed = receipt.kind === CLOSE_LOST;
  const reason =
    receiptReason(receipt, t, locale) ??
    (closed && receipt.headline ? t("brief.done.noReason") : null);
  // Only the served reason can be a model's; what stands in for it is counted.
  const voice = !!receipt.reason && receipt.reason_kind === "inference";
  return (
    <li className="brief-done-change" data-state={changeState(receipt)}>
      {showHeadline && (
        <p className="brief-done-what">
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
      {reason && (
        <SaidLine
          said={{ text: reason, voice }}
          className="brief-done-reason"
        />
      )}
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

/** What one change moved, without the deal it moved it on. */
export function ChangeWhat({
  receipt,
  inline = false,
}: Readonly<{ receipt: Receipt; inline?: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (receipt.kind === CLOSE_LOST && receipt.headline) {
    return inline
      ? t("brief.done.markedLostInline")
      : t("brief.done.markedLost");
  }
  const headline = headlineUnder(receipt, t, locale, zone);
  return inline ? <>· {headline}</> : headline;
}

// The dot a change wears on the deal's line: it stands, was undone, or a
// later change replaced it.
function changeState(receipt: Receipt): string {
  if (receipt.review?.reversed || receipt.undo?.reversed) return "undone";
  return isOpenReceipt(receipt) ? "open" : "replaced";
}

// The hour for a change from today, the day for an older one: the list spans
// as many days as changes have waited.
function changeWhen(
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
