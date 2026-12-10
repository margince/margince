// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { FocusEvidence } from "../../design-system/focuscard";
import { ACTIVITY_KIND_LABEL } from "../../design-system/timelineentry";
import { activityDay } from "../../format/activitywhen";
import { formatDayMonth } from "../../format/format";
import type { Locale, Translator } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";

type MoveBasis = components["schemas"]["DealNextBestActionEvidence"];

const VERDICT_LABELS: Record<string, MessageKey> = {
  live: "deal360.verdict.live",
  drifting: "deal360.verdict.drifting",
  blocked: "deal360.verdict.blocked",
  cold: "deal360.verdict.cold",
};

// verdictLabel names a standing for a reader. A word this build does not know
// renders as itself rather than vanishing. A fifth word from a newer server is
// still a call the card must show.
export function verdictLabel(
  standing: string,
  t: (key: MessageKey) => string,
): string {
  const key = Object.hasOwn(VERDICT_LABELS, standing)
    ? VERDICT_LABELS[standing]
    : undefined;
  return key ? t(key) : standing;
}

// The cited row in its own words: a message's channel, its far side, its date
// and its text. The rule's `text` is the server's sentence about the row, not
// the row's words, so it is never the quote.
export function basisWords(
  basis: MoveBasis,
  {
    t,
    locale,
    zone,
  }: Readonly<{ t: Translator; locale: Locale; zone: string }>,
): Pick<FocusEvidence, "head" | "quote"> {
  const mail = basis.email_summary;
  const day = basis.occurred_at
    ? activityDay(
        basis.occurred_at,
        basis.occurred_precision,
        locale,
        zone,
        formatDayMonth,
      )
    : undefined;
  const who = mail?.counterparty?.trim();
  const side =
    who && mail?.direction === "outbound"
      ? t("timeline.sentTo", { who })
      : who && mail?.direction === "inbound"
        ? t("timeline.receivedFrom", { who })
        : who;
  return {
    // An empty byline would leave its door unnamed, so the door says its verb.
    head:
      [mail && t(labelFor(ACTIVITY_KIND_LABEL, "email")), side, day]
        .filter(Boolean)
        .join(" · ") || undefined,
    quote: mail?.preview?.trim() || mail?.subject?.trim() || undefined,
  };
}
