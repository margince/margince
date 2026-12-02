import { useState } from "react";
import { Field } from "../../design-system/atoms";
import { DateInput, isoOrBlank } from "../../design-system/dateinput";
import { ErrorLine } from "../../design-system/errorline";
import { Select } from "../../design-system/select";
import { useNow } from "../../format/now";
import { dayInZone } from "../../format/timezone";
import { useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { usePipelines } from "../../lib/pipelines.queries";
import { intervalRefusalCopy } from "../../lib/problemcodecopy";
import { useAnalyticsContext } from "./analytics.context";
import { AnalyticsScopePicker } from "./analytics.scope";
import { DimensionFilters, FoldedDimensions } from "./reporting.dimensions";
import type { ReportingSelection } from "./reporting.model";

import {
  customInterval,
  customIntervalRefusal,
  type IntervalRefusal,
  REPORTING_PERIODS,
} from "./reporting.selection";

export { REPORTING_PERIODS } from "./reporting.selection";

export function ReportingFilters({
  selection,
  onChange,
  showScope = true,
  showPeriod = true,
  showPipeline = true,
  showTargets = true,
  showCloseWindow = showPipeline,
  showDimensions = false,
  dates: controlledDates,
}: Readonly<{
  showScope?: boolean;
  // False leaves the period and its dates to a control elsewhere on the page.
  showPeriod?: boolean;
  showPipeline?: boolean;
  showTargets?: boolean;
  showCloseWindow?: boolean;
  // The product, country, industry and value basis dials, for a deal view;
  // folded keeps them behind one toggle.
  showDimensions?: boolean | "folded";
  dates?: Readonly<{
    from: string;
    through: string;
    onChange: (from: string, through: string) => void;
  }>;
  selection: ReportingSelection;
  onChange: (selection: ReportingSelection) => void;
}>) {
  const t = useT();
  const zone = useCompanyZone();
  // The day the period's bounds are counted in, not the viewer's own. It is
  // read each minute, so the new day is taken once midnight passes.
  const today = isoOrBlank(dayInZone(useNow(60_000), zone)) || undefined;
  const context = useAnalyticsContext();
  // A view whose figures take no pipeline never waits on the pipelines.
  const pipelines = usePipelines(showPipeline);
  const [draftFrom, setDraftFrom] = useState(
    selection.interval
      ? dayInZone(Date.parse(selection.interval.start_at), zone)
      : "",
  );
  const [draftThrough, setDraftThrough] = useState(
    selection.interval
      ? dayInZone(Date.parse(selection.interval.end_at) - 1, zone)
      : "",
  );
  const dates = controlledDates;
  const from = dates?.from ?? draftFrom;
  const through = dates?.through ?? draftThrough;
  const refused = refusalSentence(
    t,
    customIntervalRefusal(selection.period, from, through, today),
  );
  const setDates = (start: string, end: string) => {
    if (dates) {
      dates.onChange(start, end);
      return;
    }
    setDraftFrom(start);
    setDraftThrough(end);
    onChange({
      ...selection,
      interval: askedInterval(selection.period, start, end, today, zone),
    });
  };
  return (
    <div className="reporting-toolbar">
      {showScope && context.data && (
        <AnalyticsScopePicker
          scopes={context.data.allowed_scopes}
          selected={{ ...selection.scope, label: selection.scope.label ?? "" }}
          onSelect={(scope) =>
            onChange({
              ...selection,
              scope: { ...scope, id: scope.id ?? undefined },
            })
          }
        />
      )}
      {showPeriod && (
        <Field label={t("reporting.period")}>
          {(field) => (
            <Select
              {...field}
              value={selection.period}
              options={REPORTING_PERIODS.map((value) => ({
                value,
                label: t(`reporting.${value}`),
              }))}
              onChange={(value) => {
                const period = REPORTING_PERIODS.find(
                  (candidate) => candidate === value,
                );
                if (period) onChange({ ...selection, period });
              }}
            />
          )}
        </Field>
      )}
      {showPeriod && selection.period === "custom" && (
        <>
          <Field label={t("reporting.fromDate")}>
            {(field) => (
              <DateInput
                {...field}
                value={isoOrBlank(from)}
                today={today}
                onChange={(event) => setDates(event.target.value, through)}
              />
            )}
          </Field>
          <Field label={t("reporting.throughDate")} error={refused}>
            {(field) => (
              <DateInput
                {...field}
                value={isoOrBlank(through)}
                today={today}
                onChange={(event) => setDates(from, event.target.value)}
              />
            )}
          </Field>
        </>
      )}
      {showPipeline && (
        <Field label={t("reporting.pipeline")}>
          {(field) => (
            <Select
              {...field}
              value={selection.pipeline_id ?? ""}
              options={[
                { value: "", label: t("reporting.allPipelines") },
                ...(pipelines.data ?? []).map((pipeline) => ({
                  value: pipeline.id,
                  label: pipeline.name,
                })),
              ]}
              onChange={(value) =>
                onChange({ ...selection, pipeline_id: value || undefined })
              }
            />
          )}
        </Field>
      )}
      {showTargets && (
        <Field label={t("reporting.targetBasis")}>
          {(field) => (
            <Select
              {...field}
              value={selection.target_basis}
              options={[
                { value: "month", label: t("reporting.month") },
                {
                  value: "fiscal_quarter",
                  label: t("reporting.fiscal_quarter"),
                },
              ]}
              onChange={(value) => {
                if (value === "month" || value === "fiscal_quarter")
                  onChange({ ...selection, target_basis: value });
              }}
            />
          )}
        </Field>
      )}
      {showCloseWindow && (
        <Field label={t("reporting.closeWindow")}>
          {(field) => (
            <Select
              {...field}
              value={selection.close_window}
              options={[
                { value: "all_open", label: t("reporting.all_open") },
                {
                  value: "fiscal_quarter",
                  label: t("reporting.fiscal_quarter"),
                },
              ]}
              onChange={(value) => {
                if (value === "all_open" || value === "fiscal_quarter")
                  onChange({ ...selection, close_window: value });
              }}
            />
          )}
        </Field>
      )}
      {showDimensions === "folded" ? (
        <FoldedDimensions selection={selection} onChange={onChange} />
      ) : (
        showDimensions && (
          <DimensionFilters selection={selection} onChange={onChange} />
        )
      )}
      <ErrorLine error={context.error ?? pipelines.error} />
    </div>
  );
}

function refusalSentence(
  t: ReturnType<typeof useT>,
  refusal: IntervalRefusal | null,
): string | undefined {
  return refusal ? t(intervalRefusalCopy(refusal)) : undefined;
}

// The interval a draft of two days asks for: none until both are days and the
// server would take them.
function askedInterval(
  period: ReportingSelection["period"],
  start: string,
  end: string,
  today: string | undefined,
  zone: string,
): ReportingSelection["interval"] {
  const from = isoOrBlank(start);
  const through = isoOrBlank(end);
  if (customIntervalRefusal(period, from, through, today ?? ""))
    return undefined;
  return customInterval(period, from, through, zone);
}
