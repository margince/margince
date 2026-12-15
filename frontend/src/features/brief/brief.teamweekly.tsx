// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import {
  SheetColumns,
  type SheetPiece,
} from "../../design-system/sheetcolumns";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatMoneyCompact, formatNumber } from "../../format/format";
import {
  type Locale,
  type Translator,
  useLocale,
  usePlural,
  useT,
} from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { openAnalyticsSection } from "../../lib/analytics.address";
import { useCompanyZone } from "../../lib/companyzone";
import { coverageOfWire, hasGap } from "../../lib/moneycoverage";
import {
  anyUnrecorded,
  figureReading,
  type WeeklyFigure,
  weeklyNumericStatus,
} from "./brief.numeric";
import { ReportCard } from "./brief.reportcard";
import { AgendaSummary, TeamAgenda } from "./brief.teamweeklyagenda";
import {
  coverageFinding,
  qualityFinding,
  TeamCoverage,
  TeamQuality,
} from "./brief.teamweeklycoverage";
import { OutlookPanel } from "./brief.waterfall";
import { WeeklyColophon } from "./brief.weekly.colophon";
import { FigureList, type FigureRow } from "./brief.weekly.figurelist";
import {
  type TeamWeeklyReview,
  useTeamWeeklyReview,
} from "./teamweekly.queries";

import "./brief.teamweekly.css";
import "./brief.weekly.css";

// A team's week, frozen. `/worklist/team` says what the team carries now; this
// says what last week was, so two weeks compare and neither moves.

export function TeamWeeklySection({
  teamId,
  week,
}: Readonly<{ teamId: string; week?: string }>) {
  const t = useT();
  const answer = useTeamWeeklyReview(teamId, week);
  const review = answer.data?.kind === "review" ? answer.data.review : null;
  if (!review)
    return (
      <section
        id="brief-team-weekly"
        data-testid="team-weekly"
        className="brief-weekly-sheet"
      >
        <SurfaceState
          state={
            answer.isPending ? "loading" : answer.isError ? "failed" : "empty"
          }
          loadingLabel={t("teamweekly.loading")}
          emptyLabel={t(
            answer.data?.kind === "absent" && answer.data.why === "forbidden"
              ? "teamweekly.forbidden"
              : "teamweekly.noSnapshot",
          )}
          detail={{ onRetry: () => void answer.refetch() }}
        >
          {null}
        </SurfaceState>
      </section>
    );
  return <TeamWeek review={review} />;
}

// A piece's place in the one column of a phone.
const PHONE = {
  reading: 1,
  agenda: 2,
  numbers: 3,
  quality: 4,
  forecast: 5,
  coverage: 6,
  colophon: 7,
};

/** A team's week on the same sheet as a rep's: the agenda in the middle, the
 *  team's numbers on the left, where it was landing on the right. */
function TeamWeek({ review }: Readonly<{ review: TeamWeeklyReview }>) {
  const t = useT();
  const measured = review.counts.reps_counted > 0;
  const quality = qualityFinding(review);
  const coverage = coverageFinding(review);
  const quietSections = [
    ...(quality === "quiet" ? [t("teamweekly.quiet.quality")] : []),
    ...(coverage === "quiet" ? [t("teamweekly.quiet.coverage")] : []),
  ];
  const numeric = weeklyNumericStatus(
    review.numeric_summary,
    review.leads_withheld,
  );
  const piece = (key: keyof typeof PHONE, node: ReactNode): SheetPiece => ({
    key,
    phoneOrder: PHONE[key],
    node,
  });
  return (
    <section
      id="brief-team-weekly"
      data-testid="team-weekly"
      className="brief-weekly-sheet"
    >
      <SheetColumns
        centre={[
          // A measured week opens on the agenda's head, as every column opens
          // on one; what the week says of itself stands under it.
          measured
            ? piece(
                "agenda",
                <TeamAgenda
                  review={review}
                  quietSections={quietSections}
                  intro={
                    <TeamReading review={review} measured numeric={numeric} />
                  }
                />,
              )
            : piece(
                "reading",
                <TeamReading
                  review={review}
                  measured={false}
                  numeric={numeric}
                />,
              ),
          piece(
            "colophon",
            <WeeklyColophon
              at={review.generated_at}
              weekStart={review.local_week_start}
              rule={t("teamweekly.colophon.rule")}
            />,
          ),
        ]}
        left={
          measured
            ? [
                piece(
                  "numbers",
                  <TeamNumbers review={review} basis={numeric.basis} />,
                ),
                ...(quality === "raise"
                  ? [piece("quality", <TeamQuality review={review} />)]
                  : []),
              ]
            : []
        }
        right={
          measured
            ? [
                piece("forecast", <TeamForecast review={review} />),
                ...(coverage === "raise"
                  ? [piece("coverage", <TeamCoverage review={review} />)]
                  : []),
              ]
            : []
        }
      />
    </section>
  );
}

/** What the snapshot says of itself, above the agenda. */
function TeamReading({
  review,
  measured,
  numeric,
}: Readonly<{
  review: TeamWeeklyReview;
  measured: boolean;
  numeric: ReturnType<typeof weeklyNumericStatus>;
}>) {
  const t = useT();
  // The snapshot's own summary is not printed: each of its clauses is a
  // figure, a story or a section on this sheet already.
  return (
    <div className="teamweekly-reading">
      <RepsUnread review={review} />
      {measured && <AgendaSummary review={review} />}
      {numeric.partial && (
        <p className="t-sub">{t("brief.weekly.numericPartial")}</p>
      )}
      {!measured && <p className="t-caption">{t(numeric.basis)}</p>}
    </div>
  );
}

function TeamForecast({ review }: Readonly<{ review: TeamWeeklyReview }>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <ReportCard title={t("brief.report.chapter.forecast")}>
      <OutlookPanel
        outlook={review.outlook ?? []}
        locale={locale}
        onOpenForecast={() => openAnalyticsSection("forecast")}
      />
    </ReportCard>
  );
}

/**
 * How much of the team the snapshot covers. Drawn whenever it is not zero: a
 * snapshot covering four of six members reads like a team of four.
 */
function RepsUnread({ review }: Readonly<{ review: TeamWeeklyReview }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const unread = review.reps_unread ?? 0;
  if (unread === 0) return null;
  return (
    <p className="teamweekly-coverage">
      {plural("teamweekly.repsUnread", unread, {
        count: formatNumber(unread, locale),
        counted: formatNumber(review.counts.reps_counted, locale),
      })}
    </p>
  );
}

/**
 * What the team's wins were worth, or nothing. The pipeline block is absent
 * when any member's week could not be converted. A sum over the rest would be
 * short by one member. The currency is the snapshot's.
 */
function wonValue(
  review: TeamWeeklyReview,
  locale: Locale,
  partial: string,
): string | undefined {
  const pipeline = review.pipeline;
  if (pipeline === undefined) return undefined;
  const figure = formatMoneyCompact(
    pipeline.won_minor,
    pipeline.currency,
    locale,
  );
  return hasGap(coverageOfWire(review.pipeline_coverage))
    ? `${figure} ${partial}`
    : figure;
}

/** The team's figures down one column, and what they rest on: the shared
 *  definitions without the pipeline's, a figure the team page does not print. */
function TeamNumbers({
  review,
  basis,
}: Readonly<{ review: TeamWeeklyReview; basis: MessageKey }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useCompanyZone();
  return (
    <ReportCard title={t("teamweekly.numbers")}>
      <FigureList
        testId="teamweekly-strip"
        rows={teamFigures(review, { t, locale, zone })}
      />
      <p className="t-caption">
        {t(
          basis === "brief.weekly.sharedDefinitions" ? "teamweekly.basis" : basis,
        )}
      </p>
    </ReportCard>
  );
}

function teamFigures(
  review: TeamWeeklyReview,
  place: Readonly<{ t: Translator; locale: Locale; zone: string }>,
): readonly FigureRow[] {
  const { t, locale } = place;
  const counts = review.counts;
  const { figures, partial } = weeklyNumericStatus(
    review.numeric_summary,
    review.leads_withheld,
  );
  // "Full week recorded" stands only where every figure beside it was.
  const whole =
    !partial && !anyUnrecorded(figures) && (review.reps_unread ?? 0) === 0;
  const n = (value: number) => formatNumber(value, locale);
  const won = wonValue(review, locale, t("coverage.partial"));
  const row = (
    key: string,
    label: MessageKey,
    figure: WeeklyFigure | undefined,
    shown: Readonly<{ value: string; detail?: string }>,
  ): FigureRow => {
    const read = figure ? figureReading(figures[figure], shown, place) : shown;
    return { key, label: t(label), value: read.value, caption: read.detail };
  };
  // "0 of 0" is a rate nobody could have scored, so an empty population says
  // so and nothing else.
  const share = (part: number, whole: number, none: MessageKey, why: string) =>
    whole === 0
      ? { value: t(none) }
      : {
          value: t("teamweekly.ofTotal", { part: n(part), whole: n(whole) }),
          detail: why,
        };
  return [
    row(
      "firstResponse",
      "teamweekly.card.firstResponse",
      "leads",
      share(
        counts.leads_answered_in_target,
        counts.leads_routed,
        "teamweekly.card.noLeads",
        t("teamweekly.card.firstResponseBasis", {
          breached: n(counts.leads_breached),
        }),
      ),
    ),
    row(
      "meetings",
      "teamweekly.card.meetings",
      "meetings",
      share(
        counts.meetings_with_next_step,
        counts.meetings_held,
        "teamweekly.card.noMeetings",
        t("teamweekly.card.meetingsBasis"),
      ),
    ),
    row(
      "commitments",
      "teamweekly.card.commitments",
      "commitments",
      share(
        counts.commitments_kept,
        counts.commitments_due,
        "teamweekly.card.noCommitments",
        t("teamweekly.card.commitmentsBasis"),
      ),
    ),
    row("won", "teamweekly.card.won", "won", {
      value: n(counts.deals_won),
      detail:
        won === undefined
          ? t("teamweekly.card.wonBasis", { lost: n(counts.deals_lost) })
          : t("teamweekly.card.wonBasisValue", {
              value: won,
              lost: n(counts.deals_lost),
            }),
    }),
    row("reps", "teamweekly.card.reps", undefined, {
      value: n(counts.reps_counted),
      detail: whole ? t("teamweekly.card.repsBasis") : undefined,
    }),
  ];
}
