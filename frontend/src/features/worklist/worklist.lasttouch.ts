// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// When a contact or company last wrote and when we did. Its own module, so a
// queue row can print the pair without loading the pane beside the queue.

import {
  formatActivityWhen,
  type OccurredPrecision,
} from "../../format/activitywhen";
import type { Locale, Translator } from "../../i18n";

// When somebody last wrote, or that nobody has.
//
// "Never" is a reading rather than a gap: a customer nobody has ever answered
// is the strongest case on the page for answering now, and an em dash would
// leave the reader to guess whether the fact was missing or the silence real.
// A contact's pair counts only what this reader can open (last_touch_basis).
function spoken(
  at: string | null | undefined,
  precision: OccurredPrecision,
  holder: TouchHolder,
  t: Translator,
  locale: Locale,
  zone: string,
): string {
  if (at) {
    return formatActivityWhen(at, precision, locale, zone);
  }
  return holder === "contact"
    ? t("worklist.pane.noneAccessible")
    : t("worklist.pane.never");
}

/** The two moments as any read spells them: the contact's own page and a
 *  queue row's `contact.touch` or `company.touch` carry the same pair under
 *  the same names. */
export type TouchMoments = Readonly<{
  last_inbound_at?: string | null;
  last_inbound_precision?: OccurredPrecision;
  last_outbound_at?: string | null;
  last_outbound_precision?: OccurredPrecision;
}>;

/** Whose moments they are, which is what the two terms name: a company row
 *  printing "this contact" would claim a contact the row does not have. */
export type TouchHolder = "contact" | "company";

/** The moments with the record they belong to. Absent moments are withheld. */
export type HeldTouch = Readonly<{
  holder: TouchHolder;
  moments: TouchMoments | undefined;
}>;

const TOUCH_TERMS = {
  contact: ["worklist.pane.lastInbound", "worklist.pane.lastOutbound"],
  company: ["worklist.pane.lastFromCompany", "worklist.pane.lastToCompany"],
} as const satisfies Record<TouchHolder, readonly [string, string]>;

/**
 * When they last wrote and when we did, as the two facts every surface that
 * answers a row prints — the pane beside the queue, the Brief's row in hand
 * and every queue row — so one relationship is never described two ways.
 * Spelled once here, beside the read that first carried them.
 *
 * NOTHING when the moments were withheld: a reader without the activity grant
 * is not told "Never", which is a claim about the relationship the server
 * declined to make. The caller passes nothing then, and a missing pair printed
 * as "Never" would be the wrong fact rather than no fact.
 */
export function lastTouch(
  touch: HeldTouch | undefined,
  t: Translator,
  locale: Locale,
  zone: string,
): readonly { term: string; value: string }[] {
  const moments = touch?.moments;
  if (!touch || !moments) return [];
  const [inbound, outbound] = TOUCH_TERMS[touch.holder];
  return [
    {
      term: t(inbound),
      value: spoken(
        moments.last_inbound_at,
        // A time sent without its precision is an instant.
        moments.last_inbound_precision ?? "instant",
        touch.holder,
        t,
        locale,
        zone,
      ),
    },
    {
      term: t(outbound),
      value: spoken(
        moments.last_outbound_at,
        moments.last_outbound_precision ?? "instant",
        touch.holder,
        t,
        locale,
        zone,
      ),
    },
  ];
}
