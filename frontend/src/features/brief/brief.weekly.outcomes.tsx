// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Sparkles } from "lucide-react";
import type { ReactNode } from "react";
import { AppLink } from "../../design-system/applink";
import type { SheetPiece } from "../../design-system/sheetcolumns";
import {
  SheetStory,
  type SheetStorySize,
} from "../../design-system/sheetstory";
import { formatDayLong, formatMoneyWhole } from "../../format/format";
import { type Translator, useLocale, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { routeHash } from "../../lib/router";
import { useWeeklyReviewIndex, type WeeklyReview } from "./brief.queries";
import { useFirstEdition, weekSentence } from "./brief.weeksentence";
import { sheetWords } from "./home.sheetwords";

type Deal = WeeklyReview["deals"][number];

// How many outcomes after the lead stand as stories; the rest are briefs.
const SECONDARY = 3;

/**
 * Won and lost deals, largest first, then the stage moves in the server's
 * order. Amounts compare only within the week's own currency: a minor unit of
 * one currency is no measure of another's.
 */
export function rankedOutcomes(review: WeeklyReview): readonly Deal[] {
  const currency = review.pipeline?.currency;
  const foreign = (deal: Deal) => (deal.currency_at_close === currency ? 0 : 1);
  const worth = (deal: Deal) => deal.amount_minor_at_close ?? -1;
  const closed = review.deals
    .filter((deal) => deal.outcome !== "moved")
    .sort((a, b) => foreign(a) - foreign(b) || worth(b) - worth(a));
  const moved = review.deals.filter((deal) => deal.outcome === "moved");
  return [...closed, ...moved];
}

/** The centre of the week's page: the largest outcome leads, else the
 *  editor's line for a week where nothing closed. */
export function outcomePieces(
  review: WeeklyReview,
  phoneOrder: number,
): readonly SheetPiece[] {
  const [lead, ...rest] = rankedOutcomes(review);
  const text = review.narrated_at ? review.narrative : undefined;
  if (lead === undefined)
    return [
      {
        key: "quiet",
        phoneOrder,
        node: (
          <QuietLead
            review={review}
            deck={text ? <Narrative text={text} as="span" /> : undefined}
          />
        ),
      },
    ];
  const narrative = text ? <Narrative text={text} as="p" /> : undefined;
  return [
    {
      key: storyKey(lead),
      phoneOrder,
      node: <OutcomeStory deal={lead} size="lead" body={narrative} />,
    },
    ...rest.map((deal, at) => ({
      key: storyKey(deal),
      phoneOrder,
      node: (
        <OutcomeStory
          deal={deal}
          size={at < SECONDARY ? "secondary" : "brief"}
        />
      ),
    })),
  ];
}

// One deal can both move and close in a week, so its day keeps the two apart.
function storyKey(deal: Deal): string {
  return `${deal.deal_id}-${deal.occurred_at}`;
}

function kickerOf(deal: Deal, t: Translator): string {
  if (deal.outcome === "won") return t("brief.weekly.outcome.won");
  if (deal.outcome === "lost") return t("brief.weekly.outcome.lost");
  const moved = t("brief.weekly.outcome.moved");
  return deal.to_stage_label ? `${moved} · ${deal.to_stage_label}` : moved;
}

/** One outcome: what happened as the kicker, the deal's name as it was that
 *  week, then the day and what it closed at. */
function OutcomeStory({
  deal,
  size,
  body,
}: Readonly<{ deal: Deal; size: SheetStorySize; body?: ReactNode }>) {
  const t = useT();
  const parts = {
    kicker: kickerOf(deal, t),
    level: 2 as const,
    headline: (
      <AppLink href={routeHash({ screen: "deals", id: deal.deal_id })}>
        {sheetWords(deal.label)}
      </AppLink>
    ),
    dateline: <Dateline deal={deal} />,
  };
  if (size === "lead") return <SheetStory size="lead" body={body} {...parts} />;
  return <SheetStory size={size} {...parts} />;
}

function Dateline({ deal }: Readonly<{ deal: Deal }>) {
  const { locale } = useLocale();
  const zone = useCompanyZone();
  const minor = deal.amount_minor_at_close;
  const currency = deal.currency_at_close;
  return (
    <>
      <time dateTime={deal.occurred_at}>
        {formatDayLong(deal.occurred_at, locale, zone)}
      </time>
      {deal.outcome !== "moved" && minor != null && currency && (
        <>
          {" · "}
          <span
            className="brief-weekly-amount t-num"
            data-outcome={deal.outcome}
          >
            {formatMoneyWhole(minor, currency, locale)}
          </span>
        </>
      )}
    </>
  );
}

/**
 * A week with no outcome to tell still leads with a line, never with a blank
 * centre a reader would take for a page that failed. A review that counted
 * outcomes, or none of whose sources had begun, leads with its own sentence,
 * never "none closed". It is set at the secondary size: a line saying nothing
 * happened is no news. A first edition is, so it leads at full size.
 */
function QuietLead({
  review,
  deck,
}: Readonly<{ review: WeeklyReview; deck?: ReactNode }>) {
  const t = useT();
  const { locale } = useLocale();
  const firstEdition = useFirstEdition(review);
  const published = useWeeklyReviewIndex().data ?? [];
  if (firstEdition && !firstEdition.out)
    return (
      <SheetStory
        size="lead"
        level={2}
        kicker={t("brief.weekly.firstEdition.kicker")}
        headline={t("brief.weekly.firstEdition.headline", {
          date: firstEdition.date,
        })}
        body={t("brief.weekly.firstEdition.deck")}
      />
    );
  // An earlier week opened from the stepper points on to the edition that
  // has records, when it was written.
  if (firstEdition && published.includes(firstEdition.week))
    return (
      <SheetStory
        size="secondary"
        level={2}
        kicker={t("brief.weekly.firstEdition.kicker")}
        headline={t("brief.weekly.firstEdition.out", {
          date: firstEdition.date,
        })}
      />
    );
  const { deals_won, deals_lost, deals_moved } = review.counts;
  const counted = weekSentence(review, t, locale);
  const headline =
    (firstEdition || deals_won + deals_lost + deals_moved > 0) && counted
      ? t(counted.key, counted.values)
      : t("brief.weekly.lead.quiet");
  return (
    <SheetStory
      size="secondary"
      level={2}
      kicker={t("brief.report.chapter.closed")}
      headline={headline}
      deck={deck}
    />
  );
}

/** What Margince wrote about the week. The mark sits at its end, so the
 *  paragraph still opens on its drop cap. */
function Narrative({
  text,
  as: Tag,
}: Readonly<{ text: string; as: "p" | "span" }>) {
  const t = useT();
  return (
    <Tag className="brief-report-narrative">
      {text}{" "}
      <Sparkles role="img" aria-label={t("co.assistant.aiTag")} />
    </Tag>
  );
}
