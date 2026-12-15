// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Badge, Disclosure } from "../../design-system/atoms";
import {
  SheetColumns,
  type SheetPiece,
} from "../../design-system/sheetcolumns";
import { SheetSection } from "../../design-system/sheetsection";
import { SheetStory } from "../../design-system/sheetstory";
import {
  type SectionState,
  SurfaceState,
} from "../../design-system/surfacestate";
import { useLocale, useT } from "../../i18n";
import { openAnalyticsSection } from "../../lib/analytics.address";
import { useUrlParams } from "../../lib/urlstate";
import { nothingRecorded, weeklyNumericStatus } from "./brief.numeric";
import {
  useWeeklyReview,
  useWeeklyReviewIndex,
  type WeeklyReview,
} from "./brief.queries";
import { OutlookPanel } from "./brief.waterfall";
import { showsWeekZoom, WeekZoom } from "./brief.weekly.activity";
import { LearningsPanel } from "./brief.weekly.learnings";
import { YourNumbers } from "./brief.weekly.numbers";
import { outcomePieces } from "./brief.weekly.outcomes";
import {
  NextReport,
  useWeeksListed,
  WeeksSection,
} from "./brief.weekly.rail";
import { WeekStepButtons } from "./brief.weekly.stepper";

import "./brief.weekly.css";

// The week just gone as a front page: what closed in the middle, the week's
// numbers on the left, the week ahead and the forecast on the right.
//
// It renders what was written when the week closed, and recomputes nothing.
// A retrospective that changed when you reopened it would not be one.

// A piece's place in the one column of a phone.
const PHONE = {
  story: 1,
  numbers: 3,
  plan: 4,
  constraints: 5,
  forecast: 6,
  learnings: 7,
  weeks: 8,
  next: 9,
} as const;

export function WeeklySection({
  plan,
  constraints,
}: Readonly<{
  /** The plan for the week now running, beside the report. */
  plan?: ReactNode;
  /** What that week is up against. */
  constraints?: ReactNode;
}>) {
  const t = useT();
  const [params] = useUrlParams();
  const review = useWeeklyReview(params.get("week") ?? undefined);
  const newest = useWeeklyReviewIndex().data?.[0];
  const data = review.data ?? null;
  const weeksListed = useWeeksListed();
  // The plan is live and belongs to the week now running; over an earlier
  // week it waits behind its own opener.
  const pastWeek = params.has("week") && params.get("week") !== newest;
  const ahead: SheetPiece[] = [
    ...(plan
      ? [
          {
            key: "plan",
            phoneOrder: PHONE.plan,
            node: pastWeek ? (
              <Disclosure summary={t("plan.titleThisWeek")}>{plan}</Disclosure>
            ) : (
              plan
            ),
          },
        ]
      : []),
    ...(constraints
      ? [
          {
            key: "constraints",
            phoneOrder: PHONE.constraints,
            node: constraints,
          },
        ]
      : []),
  ];
  return (
    <article id="brief-weekly" className="brief-weekly-sheet">
      {data && showsWeekZoom(data) && (
        <SheetSection title={t("brief.weekly.zoom.title")}>
          <WeekZoom review={data} />
        </SheetSection>
      )}
      <SheetColumns
        centre={
          data ? centrePieces(data) : [statePiece(readState(review))]
        }
        left={data ? leftPieces(data, weeksListed) : []}
        right={data ? [...ahead, ...rightPieces(data)] : ahead}
      />
    </article>
  );
}

/** What closed, largest first, then when the next report comes. */
function centrePieces(review: WeeklyReview): readonly SheetPiece[] {
  return [
    ...outcomePieces(review, PHONE.story),
    { key: "next", phoneOrder: PHONE.next, node: <NextReport /> },
  ];
}

function leftPieces(
  review: WeeklyReview,
  weeksListed: boolean,
): readonly SheetPiece[] {
  const numeric = weeklyNumericStatus(
    review.numeric_summary,
    review.leads_withheld,
  );
  return [
    // A week no source counted has no figure to set.
    ...(nothingRecorded(numeric.figures)
      ? []
      : [
          {
            key: "numbers",
            phoneOrder: PHONE.numbers,
            node: <YourNumbers review={review} numeric={numeric} />,
          },
        ]),
    ...(weeksListed
      ? [{ key: "weeks", phoneOrder: PHONE.weeks, node: <WeeksSection /> }]
      : []),
  ];
}

function rightPieces(review: WeeklyReview): readonly SheetPiece[] {
  return [
    {
      key: "forecast",
      phoneOrder: PHONE.forecast,
      node: <ForecastSection review={review} />,
    },
    ...(review.learnings?.items.length
      ? [
          {
            key: "learnings",
            phoneOrder: PHONE.learnings,
            node: <LearningsSection review={review} />,
          },
        ]
      : []),
  ];
}

/** The centre before a review is in hand: reading, refused, or none yet. */
function statePiece(state: SectionState): SheetPiece {
  return {
    key: "state",
    phoneOrder: PHONE.story,
    node: <ReviewState state={state} />,
  };
}

function ReviewState({ state }: Readonly<{ state: SectionState }>) {
  const t = useT();
  // A rep whose first Monday has not come round yet reads that as the lead; a
  // page of zeroes would claim a week that was measured and empty.
  if (state === "ready")
    return (
      <SheetStory size="lead" level={2} headline={t("brief.weekly.none")} />
    );
  return (
    <SurfaceState
      state={state}
      loadingLabel={t("brief.panel.weekly")}
      emptyLabel={t("brief.weekly.none")}
    >
      {null}
    </SurfaceState>
  );
}

/**
 * The way to the week before or after the one shown. The index lists the weeks
 * with a report, newest first, so a step never lands on a week nobody wrote.
 */
export function WeekStepper() {
  const [params, setParams] = useUrlParams();
  const weeks = useWeeklyReviewIndex().data ?? [];
  const shown = params.get("week") ?? weeks[0];
  if (shown === undefined || weeks.length < 2) return null;
  const at = weeks.indexOf(shown);
  const earlier = at >= 0 ? weeks[at + 1] : undefined;
  const later = at > 0 ? weeks[at - 1] : undefined;
  const open = (week: string) => () =>
    setParams(new Map([...params, ["week", week]]));
  return (
    <WeekStepButtons
      earlier={earlier === undefined ? undefined : open(earlier)}
      later={later === undefined ? undefined : open(later)}
    />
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

/** Where the week was landing, frozen with the review. */
function ForecastSection({ review }: Readonly<{ review: WeeklyReview }>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <SheetSection title={t("brief.report.chapter.forecast")}>
      <OutlookPanel
        outlook={review.outlook ?? []}
        locale={locale}
        onOpenForecast={() => openAnalyticsSection("forecast")}
      />
    </SheetSection>
  );
}

/** What the week taught; Margince wrote it, so its head carries the mark. */
function LearningsSection({ review }: Readonly<{ review: WeeklyReview }>) {
  const t = useT();
  return (
    <SheetSection
      title={t("brief.report.chapter.observations")}
      action={<Badge tone="ai">{t("co.assistant.aiTag")}</Badge>}
    >
      <LearningsPanel learnings={review.learnings} />
    </SheetSection>
  );
}
