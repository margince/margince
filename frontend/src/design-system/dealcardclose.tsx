// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { RefObject } from "react";
import { listDayNear } from "../format/listformat";
import { useLocale, useT } from "../i18n";
import { handOnTo } from "./dealowner";
import type { BoardDeal } from "./pipelineboard";
import { useTooltip } from "./tooltip";

/**
 * When an open deal is expected to close, read as a calendar day in the record's
 * zone, never as the instant midnight UTC. A day the nightly run moved and no
 * human confirmed has a dotted underline and says why on hover. A missed day is
 * the card's Overdue badge, not this line.
 */
function DealCloses({
  deal,
  day,
  zone,
  dealLink,
}: Readonly<{
  deal: BoardDeal;
  day: string;
  zone: string;
  dealLink: RefObject<HTMLAnchorElement | null>;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const why = t("deal.closesProvisional");
  const { ref, trigger, tip } = useTooltip<HTMLSpanElement>(why);
  const words = t("deal.closes", {
    date: listDayNear(day, locale, zone, new Date(deal.measuredAt)),
  });
  if (!deal.closeDateProvisional) {
    return <span className="deal-closes">{words}</span>;
  }
  return (
    <span
      className="deal-closes deal-closes-provisional"
      ref={ref}
      {...trigger}
      {...handOnTo(dealLink)}
    >
      {words}
      <span className="sr-only"> · {why}</span>
      {tip}
    </span>
  );
}

// The card's close line: the caller's own words, the day a decided deal
// closed, or the day an open one is expected to. Without one it is empty.
export function DealCardClose({
  deal,
  closed,
  zone,
  dealLink,
}: Readonly<{
  deal: BoardDeal;
  closed?: string | null;
  zone: string;
  dealLink: RefObject<HTMLAnchorElement | null>;
}>) {
  const t = useT();
  const { locale } = useLocale();
  if (closed !== undefined) {
    return <span className="deal-closes">{closed ?? t("deal.undated")}</span>;
  }
  // When a won or lost deal closed: a fact, so it carries no warning tone.
  if (deal.closedAt !== undefined) {
    return (
      <span className="deal-closes">
        {deal.closedAt
          ? t("deal.closed", {
              date: listDayNear(
                deal.closedAt,
                locale,
                zone,
                new Date(deal.measuredAt),
              ),
            })
          : t("deal.undated")}
      </span>
    );
  }
  // An open deal with no day says nothing: the words would fill most cards.
  if (!deal.closeDate) {
    return null;
  }
  return (
    <DealCloses
      deal={deal}
      day={deal.closeDate}
      zone={zone}
      dealLink={dealLink}
    />
  );
}
