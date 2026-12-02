import type { components } from "../../api/schema";
import {
  formatAnalyticsHours,
  formatAnalyticsMoney,
  formatAnalyticsNumber,
  formatAnalyticsPercentPoints,
  formatDateAbbrev,
  formatDateAbbrevRange,
  formatDateTime,
  formatNumber,
} from "../../format/format";
import type { Locale, Translator } from "../../i18n";

export type ReportingSelection = components["schemas"]["ReportingSelection"];
export type ReportingEvaluation = components["schemas"]["ReportingEvaluation"];
export type ReportingChart = components["schemas"]["ReportingChart"];
export type ReportingEvidenceRef =
  components["schemas"]["ReportingEvidenceRef"];
export type ReportingReport = components["schemas"]["ReportingReport"];

// The longest report name the server takes (`ReportingReportInput.name`).
export const REPORT_NAME_CHARACTERS = 120;

/**
 * The draft of a report that has published no charts yet, as one an agent
 * prepares. Its editor reads that draft, since the published revision is empty.
 */
export function unpublishedDraft(
  report: ReportingReport | undefined,
): number | undefined {
  return report?.selection.metrics.length === 0
    ? report.draft_revision
    : undefined;
}
export type ReportingMetricID = components["schemas"]["ReportingMetricID"];
export type ReportingBlockKind = components["schemas"]["ReportingBlockKind"];
export type ReportingEdition = components["schemas"]["ReportingEdition"];

export function reportingQuery(selection: ReportingSelection) {
  return {
    scope_kind:
      selection.scope.kind === "managed_teams"
        ? undefined
        : selection.scope.kind,
    scope_id: selection.scope.id,
    pipeline_id: selection.pipeline_id,
    period: selection.period,
    start_at: selection.interval?.start_at,
    end_at: selection.interval?.end_at,
    target_basis: selection.target_basis,
    close_window: selection.close_window,
    close_start_at: selection.close_interval?.start_at,
    close_end_at: selection.close_interval?.end_at,
    product_id: selection.product_id,
    initiative_id: selection.initiative_id,
    country: selection.country,
    industry: selection.industry,
    value_basis: selection.value_basis,
    metrics: selection.metrics,
    blocks: selection.blocks,
  };
}

export function reportingAmount(
  value: number | null | undefined,
  unit: string,
  currency: string,
  locale: Locale,
): string {
  if (value == null) return "—";
  if (reportingMoneyUnit(unit, currency))
    return currency ? formatAnalyticsMoney(value, currency, locale) : "—";
  if (unit === "hours") return formatAnalyticsHours(value, locale);
  if (unit === "ratio") return formatNumber(value, locale);
  if (unit === "percent") return formatAnalyticsPercentPoints(value, locale);
  return formatAnalyticsNumber(value, locale);
}

// Names a metric as the catalog does, in the reader's language.
export type MetricNames = (metric: ReportingMetricID) => string;

export function blockLabel(block: ReportingBlockKind, t: Translator): string {
  return t(`reporting.${block}`);
}

// What a metric's figures count, as the column or caption that names them.
export function unitLabel(unit: string, t: Translator): string {
  switch (unit) {
    case "count":
      return t("reporting.countUnit");
    case "days":
      return t("reporting.daysUnit");
    case "hours":
      return t("reporting.hoursUnit");
    case "percent":
      return "%";
    default:
      return t("reporting.amountUnit");
  }
}

export function reportingMoneyUnit(unit: string, currency: string): boolean {
  return unit === "money" || (/^[A-Z]{3}$/.test(unit) && unit === currency);
}

export function editionLabel(
  edition: ReportingEdition,
  locale: Locale,
): string {
  const context = edition.evaluation.context;
  return `${reportingPeriodLabel(context.interval, context.timezone, locale)} · ${formatDateTime(edition.captured_at, locale, context.timezone)}`;
}

export function executionLabel(
  status: string | undefined,
  t: Translator,
): string {
  switch (status) {
    case "pending":
    case "running":
    case "succeeded":
    case "partial":
    case "failed":
    case "suspended":
    case "skipped":
      return t(`reporting.execution.${status}`);
    default:
      return "";
  }
}

export function reportingCompactAmount(
  value: number | null | undefined,
  unit: string,
  currency: string,
  locale: Locale,
): string {
  return value != null && reportingMoneyUnit(unit, currency)
    ? currency
      ? formatAnalyticsMoney(value, currency, locale)
      : "—"
    : reportingAmount(value, unit, currency, locale);
}

// A period read at its first instant, such as this week at Monday midnight.
export function reportingPeriodIsEmpty(interval: {
  start_at: string;
  end_at: string;
}): boolean {
  return Date.parse(interval.end_at) <= Date.parse(interval.start_at);
}

export function reportingPeriodLabel(
  interval: { start_at: string; end_at: string },
  zone: string,
  locale: Locale,
): string {
  // An empty period has no last day to name, only the day it starts.
  if (reportingPeriodIsEmpty(interval)) {
    return formatDateAbbrev(interval.start_at, locale, zone);
  }
  return formatDateAbbrevRange(
    interval.start_at,
    new Date(Date.parse(interval.end_at) - 1).toISOString(),
    locale,
    zone,
  );
}

export type ReportAction = {
  kind: "duplicate" | "archive" | "restore" | "freeze";
  report: ReportingReport;
  key: string;
  name?: string;
};
export function editionStatus(
  edition: ReportingEdition,
  t: Translator,
): string {
  if (edition.expired) return t("reporting.expired");
  if (edition.redacted) return t("reporting.redacted");
  if (edition.withheld) return t("reporting.withheld");
  return edition.name;
}
