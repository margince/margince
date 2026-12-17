// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { TimelineEvent } from "../../../design-system/standingtimeline";
import { formatMoneyCompact, formatPercent } from "../../../format/format";
import type { Locale, Translator } from "../../../i18n";
import type { MessageKey } from "../../../i18n/en";
import { closeDayIsInstant, closeDayOf } from "../../../lib/closeday";
import { labelFor } from "../../../lib/labelfor";
import type { DealStandingInputs } from "./dealstanding";

// The close is the day the deal closed once it is won or lost, and the horizon
// ahead while it is open.
const CLOSE_TITLE: Record<DealStandingInputs["deal"]["status"], MessageKey> = {
  open: "deals.close",
  won: "deals.statusWon",
  lost: "deals.statusLost",
};

// An open deal's close card adds what the label cannot: its stage, odds and value.
export function closeEvent(
  deal: DealStandingInputs["deal"],
  stages: DealStandingInputs["stages"],
  day: (iso: string) => string,
  { t, locale }: Readonly<{ t: Translator; locale: Locale }>,
): TimelineEvent[] {
  const closeDay = closeDayOf(deal);
  if (!closeDay) {
    return [];
  }
  const open = deal.status === "open";
  const odds = open && deal.win_probability != null;
  return [
    {
      key: "close",
      at: closeDay,
      precision: closeDayIsInstant(deal) ? "instant" : "day",
      title: t(labelFor(CLOSE_TITLE, deal.status)),
      sub: [
        day(closeDay),
        open && stages.find((stage) => stage.id === deal.stage_id)?.name,
        odds &&
          t("standing.timeline.winChance", {
            percent: formatPercent((deal.win_probability ?? 0) / 100, locale),
          }),
        deal.amount_minor != null && deal.currency
          ? formatMoneyCompact(deal.amount_minor, deal.currency, locale)
          : undefined,
      ]
        .filter(Boolean)
        .join(" · "),
      kind: "end",
      noun: t("standing.timeline.stop.close"),
      outcome: deal.status === "open" ? undefined : deal.status,
    },
  ];
}
