// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Button, Card, Disclosure } from "../../design-system/atoms";
import { ChevronLeft, ChevronRight } from "../../design-system/icons";
import { Panel, PanelBody } from "../../design-system/panel";
import { SparksMark } from "../../design-system/sparksmark";
import {
  type SectionState,
  SurfaceState,
} from "../../design-system/surfacestate";
import { Voice } from "../../design-system/voice";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { openAnalyticsSection } from "../../lib/analytics.address";
import { useUrlParams } from "../../lib/urlstate";
import { weeklyNumericStatus } from "./brief.numeric";
import {
  useWeeklyReview,
  useWeeklyReviewIndex,
  type WeeklyReview,
} from "./brief.queries";
import { ReportCard } from "./brief.reportcard";
import { OutlookPanel } from "./brief.waterfall";
import { ActivityTotal, WeekActivity } from "./brief.weekly.activity";
import {
  ClosedDeals,
  ClosedTotal,
  MovedCount,
  MovedDeals,
} from "./brief.weekly.deals";
import { FiguresTable, HeadlineFigures } from "./brief.weekly.figures";
import { LearningsPanel } from "./brief.weekly.learnings";
import { ScorecardPanel } from "./brief.weekly.scorecard";
import { WeeklyWorkings } from "./brief.weekly.workings";

import "./brief.weekly.css";

// The week just gone, on Brief, as a report read top to bottom.
//
// No nav entry: the week is a view of the same work Today opens. Past weeks
// open through the stepper beside the title.
//
// It renders what was written when the week closed, and recomputes nothing.
// A retrospective that changed when you reopened it would not be one.

export function WeeklySection({
  plan,
}: Readonly<{
  /** The plan for the week now running. */
  plan?: ReactNode;
}>) {
  const t = useT();
  const [params] = useUrlParams();
  const review = useWeeklyReview(params.get("week") ?? undefined);
  const newest = useWeeklyReviewIndex().data?.[0];
  const data = review.data ?? null;
  // The report is what was written when its week closed. The plan is live and
  // belongs to the week now running: what is left to do stands right under the
  // week's outcomes. Over an earlier week it waits behind its own opener.
  const pastWeek = params.has("week") && params.get("week") !== newest;
  return (
    <>
      <div className="brief-report">
        <article id="brief-weekly" className="brief-report-outcomes">
          {data && <WeeklyNarrative review={data} />}
          <WeeklyOutcomes review={data} state={readState(review)} />
        </article>
        {!pastWeek && plan}
        {data && <WeeklySections review={data} />}
      </div>
      {plan && pastWeek && (
        <Disclosure summary={t("plan.titleThisWeek")}>{plan}</Disclosure>
      )}
    </>
  );
}

/**
 * The way to the week before or after the one shown. The index lists the weeks
 * with a report, newest first, so a step never lands on a week nobody wrote.
 */
export function WeekStepper() {
  const t = useT();
  const [params, setParams] = useUrlParams();
  const weeks = useWeeklyReviewIndex().data ?? [];
  const shown = params.get("week") ?? weeks[0];
  if (shown === undefined || weeks.length < 2) return null;
  const at = weeks.indexOf(shown);
  const earlier = at >= 0 ? weeks[at + 1] : undefined;
  const later = at > 0 ? weeks[at - 1] : undefined;
  const open = (week: string) =>
    setParams(new Map([...params, ["week", week]]));
  return (
    <nav
      className="brief-report-stepper"
      aria-label={t("brief.weekly.pickWeek")}
    >
      <Button
        variant="ghost"
        iconOnly
        aria-label={t("brief.report.earlier")}
        disabled={earlier === undefined}
        onClick={() => earlier && open(earlier)}
      >
        <ChevronLeft aria-hidden="true" />
      </Button>
      <Button
        variant="ghost"
        iconOnly
        aria-label={t("brief.report.later")}
        disabled={later === undefined}
        onClick={() => later && open(later)}
      >
        <ChevronRight aria-hidden="true" />
      </Button>
    </nav>
  );
}

/**
 * What Margince wrote about the week, as the report's opening paragraph.
 *
 * A review with no sentence can mean a pass ran and found the week
 * unremarkable, or that no pass ran at all; `narrated_at` separates the two.
 * Without one, the head's counted sentence opens the report instead.
 */
function WeeklyNarrative({ review }: Readonly<{ review: WeeklyReview }>) {
  if (!review.narrated_at || !review.narrative) {
    return null;
  }
  return (
    <Card as="div">
      <Voice kind="summary" data-testid="weekly-narrative">
        {review.narrative}
      </Voice>
    </Card>
  );
}

/** What one read says about itself, in the state vocabulary every section
 *  draws from. */
function readState(
  query: Readonly<{ isError: boolean; isPending: boolean }>,
): SectionState {
  if (query.isError) {
    return "failed";
  }
  return query.isPending ? "loading" : "ready";
}

/** The week's outcomes once, at the head of the report. */
function WeeklyOutcomes({
  review,
  state,
}: Readonly<{
  review: WeeklyReview | null;
  state: SectionState;
}>) {
  const t = useT();
  if (state !== "ready" || review === null) {
    // A rep whose first Monday has not come round yet says so; a page of
    // zeroes would claim a week that was measured and empty.
    return (
      <SurfaceState
        state={state === "ready" ? "empty" : state}
        emptyLabel={t("brief.weekly.none")}
        loadingLabel={t("brief.panel.weekly")}
      >
        {null}
      </SurfaceState>
    );
  }
  const numeric = weeklyNumericStatus(
    review.numeric_summary,
    review.leads_withheld,
  );
  return (
    <Panel className="brief-report-summary">
      <HeadlineFigures review={review} figures={numeric.figures} />
    </Panel>
  );
}

function WeeklySections({ review }: Readonly<{ review: WeeklyReview }>) {
  const { before, beside, after } = reportSections(review);
  return (
    <>
      {before.map(drawn)}
      {beside.length > 0 && (
        <div className="brief-report-columns">{beside.map(drawn)}</div>
      )}
      {after.map(drawn)}
    </>
  );
}

const drawn = ({ key, ...section }: Section) => (
  <ReportSection key={key} {...section} />
);

function ReportSection({ title, body, ...rest }: Omit<Section, "key">) {
  const t = useT();
  return (
    <ReportCard title={t(title)} {...rest}>
      {body}
    </ReportCard>
  );
}

type Section = Readonly<{
  key: string;
  title: MessageKey;
  aside?: ReactNode;
  footer?: ReactNode;
  body: ReactNode;
}>;

/**
 * The sections this week has something to say in, in reading order: what
 * happened, what it taught, then the week ahead and the full record. A section
 * with nothing in it is left out.
 */
function reportSections(review: WeeklyReview) {
  const numeric = weeklyNumericStatus(
    review.numeric_summary,
    review.leads_withheld,
  );
  const closed = review.deals.filter((deal) => deal.outcome !== "moved");
  const moved = review.deals.filter((deal) => deal.outcome === "moved");
  const learnings = review.learnings;
  // Absent on an older review and for a reader who may not read activities.
  const days = review.daily_activity;
  const optional = (when: unknown, section: Section) => (when ? [section] : []);
  const before = [
    ...optional(closed.length > 0, {
      key: "closed",
      title: "brief.report.chapter.closed",
      aside: <ClosedTotal review={review} />,
      body: <ClosedDeals deals={closed} />,
    }),
    ...optional(moved.length > 0, {
      key: "movement",
      title: "brief.report.chapter.movement",
      // The lines are capped for reading; the frozen count is complete.
      aside: <MovedCount count={review.counts.deals_moved} />,
      body: <MovedDeals deals={moved} />,
    }),
  ];
  const beside = [
    ...optional(days, {
      key: "activity",
      title: "brief.weekly.activity.title",
      aside: <ActivityTotal days={days ?? []} />,
      body: <WeekActivity days={days ?? []} />,
    }),
    ...optional(learnings?.items.length, {
      key: "observations",
      title: "brief.report.chapter.observations",
      aside: <AiAssisted />,
      body: <LearningsPanel learnings={learnings} />,
    }),
  ];
  const after: readonly Section[] = [
    {
      key: "forecast",
      title: "brief.report.chapter.forecast",
      body: (
        <PanelBody>
          <Forecast review={review} />
        </PanelBody>
      ),
    },
    {
      key: "figures",
      title: "brief.report.chapter.figures",
      footer: (
        <FiguresFootnote partial={numeric.partial} basis={numeric.basis} />
      ),
      body: <FiguresBreakdown review={review} figures={numeric.figures} />,
    },
  ];
  return { before, beside, after };
}

/** Who found it, as print: the mark and its word. */
function AiAssisted() {
  const t = useT();
  return (
    <span className="t-caption">
      <SparksMark /> {t("aiBadge.assisted")}
    </span>
  );
}

/** Whether the week carries a scorecard with a block to show. */
function scorecardRows(review: WeeklyReview): boolean {
  const card = review.scorecard;
  return Boolean(card && (card.lead || card.deal));
}

/** Where the week was landing, frozen with the review. */
function Forecast({ review }: Readonly<{ review: WeeklyReview }>) {
  const { locale } = useLocale();
  return (
    <OutlookPanel
      outlook={review.outlook ?? []}
      locale={locale}
      onOpenForecast={() => openAnalyticsSection("forecast")}
    />
  );
}

/**
 * The scorecard, every figure beside the week before, and the workings, in one
 * breakdown the reader opens. The headline above already says how the week
 * went.
 */
function FiguresBreakdown({
  review,
  figures,
}: Readonly<{
  review: WeeklyReview;
  figures: ReturnType<typeof weeklyNumericStatus>["figures"];
}>) {
  const t = useT();
  return (
    <PanelBody>
      <Disclosure summary={t("brief.report.breakdown")}>
        {scorecardRows(review) && (
          <ScorecardPanel
            scorecard={review.scorecard}
            weekStart={review.local_week_start}
            meetingsWithheld={review.meetings_withheld}
          />
        )}
        <FiguresTable review={review} figures={figures} />
        <WeeklyWorkings counts={review.counts} figures={figures} />
      </Disclosure>
    </PanelBody>
  );
}

/**
 * What the figures rest on, behind its own opener. A partial read stays in
 * view: it changes how far the figures can be trusted.
 */
function FiguresFootnote({
  partial,
  basis,
}: Readonly<{ partial: boolean; basis: MessageKey }>) {
  const t = useT();
  return (
    <>
      {partial && (
        <p className="t-caption brief-report-footnote">
          {t("brief.weekly.numericPartial")}
        </p>
      )}
      <Disclosure summary={t("brief.report.howCounted")}>
        <p className="t-caption brief-report-footnote">
          {t("brief.weekly.basis")} {t(basis)}
        </p>
      </Disclosure>
    </>
  );
}
