import { type ReactNode, Suspense } from "react";
import { PendingBody } from "../../design-system/atoms";
import { CardBoundary } from "../../design-system/cardboundary";
import { Heading } from "../../design-system/heading";
import { QueryGate } from "../../design-system/querystates";
import { Meter, SparkBars, Sparkline } from "../../design-system/readings";
import { useLocale, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { ChartTray, leadFigure, type TrayItem } from "./analytics.charttray";
import { readingValue } from "./analytics.overview.readings";
import { AssessmentCard } from "./reporting.assessmentcard";
import { chartTitle } from "./reporting.chartlabel";
import { ChartPanel } from "./reporting.chartpanel";
import {
  type LaidOutItem,
  type LaidOutSection,
  laidOut,
} from "./reporting.layout";
import { MetricsTable } from "./reporting.metricstable";
import type {
  ReportingChart,
  ReportingEvaluation,
  ReportingEvidenceRef,
  ReportingSelection,
} from "./reporting.model";
import { useMetricNames, useReportingCatalog } from "./reporting.queries";
import type { KeptQuestions, ReportRevision } from "./reporting.questioncard";
import { ResultsSummary } from "./reporting.summary";
import { TargetComparison } from "./reporting.targetcomparison";
import { WrittenSummary } from "./reporting.written";
import "./analytics.board.css";
import "./analytics.css";
import "./reporting.css";

const QuestionCard = lazy(
  async () => ({
    default: (await import("./reporting.questioncard")).QuestionCard,
  }),
  "complete",
  CardBoundary,
);

type EvidenceAction = (reference: ReportingEvidenceRef) => void;

export function ReportingCharts({
  evaluation,
  report,
  editionId,
  kept,
  afterSummary,
  onEvidence,
  onApplySelection,
  rolePreview,
  board = false,
}: Readonly<{
  evaluation: ReportingEvaluation;
  // The saved report and revision this evaluation reads, which a bound
  // question card asks the server about.
  report?: ReportRevision;
  editionId?: string;
  // What a sent edition kept of its question cards.
  kept?: KeptQuestions;
  // Drawn between the headline readings and the charts: what a reader should
  // act on before reading further.
  afterSummary?: ReactNode;
  onEvidence: EvidenceAction;
  // Switches the page to a selection the server offers, where it can.
  onApplySelection?: (selection: ReportingSelection) => void;
  // Set while the page shows the report as a role reads it.
  rolePreview?: boolean;
  // An Analytics tab: figures on one sheet, progress to target in the rail
  // beside it. "sheet" draws the sheet's sections alone, for a sheet the page
  // already holds. A saved layout keeps its own sections.
  board?: boolean | "sheet";
}>) {
  const t = useT();
  // Every card names its metric from the catalog, so the page waits for it
  // rather than show an id.
  const catalog = useReportingCatalog();
  const charts = pageCharts(evaluation);
  // Said once for the page: on every card it would repeat one fact many times.
  const withheld =
    evaluation.metrics.some((metric) => metric.coverage.withheld) ||
    evaluation.charts.some((chart) => chart.coverage.withheld);
  const sections: readonly LaidOutSection[] = evaluation.selection.layout
    ? laidOut(evaluation.selection.layout, charts)
    : [{ items: charts.map((chart) => ({ chart, full: false })) }];
  // The summary is written once: on its card where the layout places one.
  const placesAssessment = sections.some((section) =>
    section.items.some((item) => "assessment" in item),
  );
  return (
    <QueryGate query={catalog} pendingLabel={t("reporting.metrics")}>
      {() => (
        <div
          className={
            board === "sheet" ? "reporting-results-part" : "reporting-results"
          }
        >
          {!placesAssessment && (
            <WrittenSummary evaluation={evaluation} readOut={Boolean(board)} />
          )}
          {board && !evaluation.selection.layout ? (
            <BoardResults
              inSheet={board === "sheet"}
              evaluation={evaluation}
              charts={charts}
              withheld={withheld}
              afterSummary={afterSummary}
              onEvidence={onEvidence}
              onApplySelection={onApplySelection}
            />
          ) : (
            <>
              <ResultsSummary evaluation={evaluation} onEvidence={onEvidence} />
              <TargetComparison
                evaluation={evaluation}
                onApply={onApplySelection}
              />
              {withheld && (
                <p className="t-caption">{t("reporting.withheld")}</p>
              )}
              {afterSummary}
              {sections.map((section) => (
                <ChartSection
                  // A card is placed once, so a section's first item names it.
                  key={section.items[0] ? itemKey(section.items[0]) : "empty"}
                  section={section}
                  evaluation={evaluation}
                  report={report}
                  editionId={editionId}
                  onEvidence={onEvidence}
                  questions={questionMode(editionId, rolePreview)}
                  kept={kept}
                />
              ))}
              <MetricsTable evaluation={evaluation} onEvidence={onEvidence} />
            </>
          )}
        </div>
      )}
    </QueryGate>
  );
}

// The board form of one evaluation. On a tab of its own the figures lead
// beside what to act on. The charts sit behind one tray of tabs over a single
// chart. Drawn into a sheet the page holds, every section stays on it.
function BoardResults({
  inSheet,
  evaluation,
  charts,
  withheld,
  afterSummary,
  onEvidence,
  onApplySelection,
}: Readonly<{
  inSheet: boolean;
  evaluation: ReportingEvaluation;
  charts: readonly ReportingChart[];
  withheld: boolean;
  afterSummary?: ReactNode;
  onEvidence: EvidenceAction;
  onApplySelection?: (selection: ReportingSelection) => void;
}>) {
  const t = useT();
  const figures = (
    <>
      <ResultsSummary
        evaluation={evaluation}
        density="plate"
        lead={!inSheet}
        captioned
        onEvidence={onEvidence}
      />
      <TargetComparison evaluation={evaluation} onApply={onApplySelection} />
      {withheld && <p className="t-caption">{t("reporting.withheld")}</p>}
    </>
  );
  if (inSheet)
    return (
      <SheetResults
        figures={figures}
        evaluation={evaluation}
        charts={charts}
        afterSummary={afterSummary}
        onEvidence={onEvidence}
      />
    );
  return (
    <div className="analytics-review">
      <div className="analytics-lead-row-top">
        <section
          className="analytics-lead"
          aria-label={t("analytics.overview.readings")}
        >
          {figures}
        </section>
        {afterSummary}
      </div>
      <BoardTray
        evaluation={evaluation}
        charts={charts}
        onEvidence={onEvidence}
      />
      <MetricsTable evaluation={evaluation} onEvidence={onEvidence} />
    </div>
  );
}

// The board's charts as tabs over one chart.
function BoardTray({
  evaluation,
  charts,
  onEvidence,
}: Readonly<{
  evaluation: ReportingEvaluation;
  charts: readonly ReportingChart[];
  onEvidence: EvidenceAction;
}>) {
  return <ChartTray items={useChartTabs(evaluation, charts, onEvidence)} />;
}

/**
 * Each chart as a tab of a tray, over the chart itself. A tab holds the
 * chart's name, the figure that heads it and a small drawing of its points.
 */
export function useChartTabs(
  evaluation: ReportingEvaluation,
  charts: readonly ReportingChart[],
  onEvidence: EvidenceAction,
): TrayItem[] {
  const t = useT();
  const { locale } = useLocale();
  const metricName = useMetricNames();
  return charts.map((chart) => {
    const title = chartTitle(chart, evaluation, t, metricName);
    const values = chart.points.map((point) => point.value ?? 0);
    const reading = evaluation.metrics.find(
      (metric) => metric.id === chart.metric,
    );
    const figure = reading
      ? { value: readingValue(reading, evaluation, t, locale) }
      : leadFigure(chart, evaluation.context.currency, locale);
    return {
      key: `${chart.kind}.${chart.metric}`,
      label: title,
      ...figure,
      glyph: <ChartGlyph chart={chart} values={values} label={title} />,
      panel: (
        <ChartPanel
          chart={chart}
          wide
          section
          evaluation={evaluation}
          onEvidence={onEvidence}
        />
      ),
    };
  });
}

// A trend draws as a line, progress to a target as its meter, every other
// chart as bars of its points.
function ChartGlyph({
  chart,
  values,
  label,
}: Readonly<{ chart: ReportingChart; values: number[]; label: string }>) {
  if (chart.kind === "bookings_trend")
    return <Sparkline points={values} label={label} />;
  const goal = chart.points[0];
  if (chart.kind === "target_progress" && goal?.target)
    return (
      <Meter
        value={goal.value ?? 0}
        max={goal.target}
        label={label}
        dense
        flat
      />
    );
  return <SparkBars values={values} label={label} />;
}

// The sections of a sheet the page already holds. The figures come first,
// then what to act on. Then each chart, a split by group paired with the next.
function SheetResults({
  figures,
  evaluation,
  charts,
  afterSummary,
  onEvidence,
}: Readonly<{
  figures: ReactNode;
  evaluation: ReportingEvaluation;
  charts: readonly ReportingChart[];
  afterSummary?: ReactNode;
  onEvidence: EvidenceAction;
}>) {
  const wide = wideCharts(
    charts,
    charts.map((chart) => chart.kind !== "breakdown"),
  );
  return (
    <>
      {figures}
      {afterSummary}
      {charts.length > 0 && (
        <div className="reporting-grid reporting-sheet-grid">
          {charts.map((chart, index) => (
            <ChartPanel
              key={`${chart.kind}:${chart.metric}`}
              chart={chart}
              wide={wide[index] === true}
              section
              evaluation={evaluation}
              onEvidence={onEvidence}
            />
          ))}
        </div>
      )}
      <MetricsTable evaluation={evaluation} onEvidence={onEvidence} />
    </>
  );
}

/**
 * The charts the page draws from an evaluation. A target chart with no target
 * is left out, and the accepted-opportunities series joins the meetings chart.
 * A preview reads the same list, so it shows what adding the card will.
 */
export function pageCharts(evaluation: ReportingEvaluation): ReportingChart[] {
  return evaluation.charts.filter(
    (chart) =>
      chart.kind !== "metric_reading" &&
      (chart.kind !== "target_progress" ||
        chart.points.some((point) => point.target != null)) &&
      !(
        chart.kind === "sdr_outcomes" &&
        chart.metric === "accepted_opportunities" &&
        // The meetings chart draws both series, unless its own reading
        // failed; then the acceptance series keeps its own card.
        evaluation.charts.some(
          (other) =>
            other.kind === "sdr_outcomes" &&
            other.metric === "meetings_held" &&
            other.coverage.status !== "failed",
        )
      ),
  );
}

// One section of the layout: its heading, when it has one, over its charts.
function ChartSection({
  section,
  evaluation,
  report,
  editionId,
  onEvidence,
  questions,
  kept,
}: Readonly<{
  section: LaidOutSection;
  evaluation: ReportingEvaluation;
  report?: ReportRevision;
  editionId?: string;
  onEvidence: EvidenceAction;
  questions: "live" | "frozen" | "preview";
  kept?: KeptQuestions;
}>) {
  const t = useT();
  const wide = pairWidths(
    section.items.map(
      (item) =>
        item.full || ("chart" in item && WIDE_KINDS.has(item.chart.kind)),
    ),
  );
  return (
    <section className="reporting-section">
      {section.title && (
        <Heading as="h3" size="small">
          {section.title}
        </Heading>
      )}
      <div className="reporting-grid">
        {section.items.map((item, index) =>
          "chart" in item ? (
            <ChartPanel
              key={itemKey(item)}
              chart={item.chart}
              wide={wide[index] === true}
              evaluation={evaluation}
              editionId={editionId}
              onEvidence={onEvidence}
            />
          ) : "assessment" in item ? (
            <AssessmentCard
              key={itemKey(item)}
              evaluation={evaluation}
              wide={wide[index] === true}
            />
          ) : (
            <Suspense
              key={itemKey(item)}
              fallback={<PendingBody label={t("common.loading")} />}
            >
              <QuestionCard
                card={item.question}
                wide={wide[index] === true}
                evaluation={evaluation}
                report={report}
                mode={questions}
                kept={kept}
              />
            </Suspense>
          ),
        )}
      </div>
    </section>
  );
}

function questionMode(
  editionId: string | undefined,
  rolePreview: boolean | undefined,
): "live" | "frozen" | "preview" {
  if (editionId !== undefined) return "frozen";
  return rolePreview ? "preview" : "live";
}

function itemKey(item: LaidOutItem): string {
  if ("chart" in item) return `${item.chart.kind}:${item.chart.metric}`;
  if ("assessment" in item) return `assessment:${item.assessment.id}`;
  return `question:${item.question.id}`;
}

// One chart in its panel. The head holds the title and one quiet door to what
// the figure was read from. What it covers and the door to its records share
// one foot line, so a row of cards reads as titles over charts.
// Kinds that need the page's whole width. The waterfall's steps and the
// outcomes table each need more room than half a row.
const WIDE_KINDS: ReadonlySet<ReportingChart["kind"]> = new Set([
  "pipeline_movement",
  "sdr_outcomes",
]);

// Which charts span the whole row: a kind that needs it, or one its card makes
// full. A half-width chart with no partner beside it spans too, or the grid
// leaves the other half of its row empty.
export function wideCharts(
  charts: readonly ReportingChart[],
  full: readonly boolean[] = [],
): boolean[] {
  return pairWidths(
    charts.map(
      (chart, index) => WIDE_KINDS.has(chart.kind) || full[index] === true,
    ),
  );
}

// Spans an unpaired half item across its row, given which items span already.
function pairWidths(spans: readonly boolean[]): boolean[] {
  const wide = [...spans];
  let unpaired: number | null = null;
  for (const [index, isWide] of wide.entries()) {
    if (!isWide && unpaired == null) {
      unpaired = index;
      continue;
    }
    if (isWide && unpaired != null) wide[unpaired] = true;
    unpaired = null;
  }
  if (unpaired != null) wide[unpaired] = true;
  return wide;
}
