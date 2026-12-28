// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useChangeWords } from "../../components/changelist";
import { ReceiptDetail } from "../../components/receiptdetail";
import { ReceiptVerbs } from "../../components/receiptverbs";
import { Voice } from "../../design-system/voice";
import { VoiceBlock } from "../../design-system/voiceblock";
import { wholeEnd } from "../../design-system/voiceend";
import { sameCalendarDay } from "../../format/calendarday";
import {
  formatDateTime,
  formatDayMonth,
  formatTimeOfDay,
} from "../../format/format";
import { type Locale, useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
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
  const reason = toldByHeadline(receipt)
    ? null
    : receiptReason(receipt, t, locale);
  return (
    <li className="brief-done-change" data-state={changeState(receipt)}>
      {(showHeadline || reason) && (
        <VoiceBlock
          meta={
            closed && receipt.headline && !reason && t("brief.done.noReason")
          }
        >
          <Voice inline>
            {showHeadline && reason ? (
              <strong>
                <ChangeWhat receipt={receipt} />
              </strong>
            ) : (
              showHeadline && <ChangeWhat receipt={receipt} />
            )}
            {reason && (
              <span className="brief-done-reason">{wholeEnd(reason)}</span>
            )}
          </Voice>
        </VoiceBlock>
      )}
      <time
        className="t-caption brief-done-when"
        dateTime={receipt.occurred_at}
        title={formatDateTime(receipt.occurred_at, locale, zone)}
      >
        {changeWhen(receipt.occurred_at, asOf, locale, zone)}
      </time>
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

// A receipt from an older server sends no headline, so its summary is drawn
// there, which ends in the reason.
function toldByHeadline(receipt: Receipt): boolean {
  return Boolean(
    receipt.reason &&
      receipt.summary &&
      !receipt.headline &&
      !receipt.close_date_change,
  );
}

/** The one field each kind of change is about, as the audit names it. */
const MOVED: Readonly<
  Record<string, Readonly<{ field: string; label: MessageKey }>>
> = {
  deal_amount: { field: "amount_minor", label: "daily.lead.value" },
  deal_probability: { field: "win_probability", label: "daily.deals.chance" },
  stage_move: { field: "stage_id", label: "daily.lead.stage" },
};

/** What one change moved, without the deal it moved it on. */
export function ChangeWhat({
  receipt,
  inline = false,
}: Readonly<{ receipt: Receipt; inline?: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const moved = useChangeWords();
  // The server writes its headline in English. Where the values came with it,
  // the reader's own language words them.
  const about = MOVED[receipt.kind];
  const change =
    about && receipt.changes?.find((c) => c.field.startsWith(about.field));
  if (about && change?.type) {
    return `${t(about.label)} ${moved(change).moved}`;
  }
  if (receipt.kind === CLOSE_LOST && receipt.headline) {
    return t("brief.done.markedLost");
  }
  const headline = headlineUnder(receipt, t, locale, zone);
  return inline ? headline : wholeEnd(headline);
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
