// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { UseQueryResult } from "@tanstack/react-query";
import { type ReactNode, Suspense } from "react";
import { EmptyState } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { QueryGate } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { drawnChart } from "./analytics.overview.board";
import { HeroAside, HeroFacts } from "./analytics.overview.hero";
import { SalesLead } from "./analytics.overview.lead";
import { SalesLeadFigures } from "./analytics.overview.metrics";
import { drawableTrend } from "./analytics.overview.readings";
import { OpenPipelineLine } from "./analytics.overview.salesreadings";
import { SalesTray } from "./analytics.overview.tray";

import type {
  ReportingEvaluation,
  ReportingEvidenceRef,
  ReportingSelection,
} from "./reporting.model";

const QuarterTrajectory = lazy(async () => ({
  default: (await import("./analytics.overview.trajectory")).QuarterTrajectory,
}));

// The review's figures: Sales won leading beside the written summary, then
// the readings as a tray of tabs over one chart. An address the server refused
// says why instead.
export function SalesFigures({
  dated,
  query,
  invalid,
  forecastHref,
  charts,
  summary,
  onApply,
  onEvidence,
  targetSetup,
}: Readonly<{
  // False while a custom interval lacks a day: no read is asked, so the
  // query would sit pending forever.
  dated: boolean;
  query: UseQueryResult<ReportingEvaluation>;
  invalid: boolean;
  forecastHref: string;
  charts: UseQueryResult<ReportingEvaluation> | undefined;
  // The written summary, beside the lead.
  summary: ReactNode;
  onApply: (selection: ReportingSelection) => void;
  onEvidence: (
    reference: ReportingEvidenceRef,
    from?: ReportingEvaluation,
  ) => void;
  targetSetup: ReactNode;
}>) {
  const t = useT();
  if (!dated) return <EmptyState>{t("reporting.chooseDates")}</EmptyState>;
  if (invalid) return <ErrorLine error={query.error} />;
  const chartsRead = charts?.isError ? undefined : charts?.data;
  return (
    <QueryGate query={query} pendingLabel={t("analytics.overview.sales")}>
      {(evaluation) => (
        <>
          {/* One region for the lead and the figures that qualify it; the
              box draws nothing, so the page keeps its one rhythm. */}
          <section
            className="analytics-readings"
            aria-label={t("analytics.overview.readings")}
          >
            <div className="analytics-lead-row-top">
              <SalesLead
                evaluation={evaluation}
                aside={
                  <HeroAside
                    evaluation={evaluation}
                    onApply={onApply}
                    targetSetup={targetSetup}
                  />
                }
                facts={
                  <HeroFacts evaluation={evaluation} charts={chartsRead} />
                }
                onEvidence={onEvidence}
              />
              {summary}
            </div>
            {/* The qualifying figures span the page, so the lead and the outlook
              beside it stay level. */}
            <SalesLeadFigures
              evaluation={evaluation}
              forecastHref={forecastHref}
              onEvidence={onEvidence}
            />
          </section>
          {!(chartsRead && drawnChart(chartsRead, "stage_distribution")) && (
            <OpenPipelineLine evaluation={evaluation} onEvidence={onEvidence} />
          )}
          <SalesTray
            evaluation={evaluation}
            charts={charts}
            forecastHref={forecastHref}
            onEvidence={onEvidence}
            trajectory={
              chartsRead &&
              drawableTrend(chartsRead) && (
                <Suspense fallback={null}>
                  <QuarterTrajectory
                    evaluation={evaluation}
                    charts={chartsRead}
                    onEvidence={onEvidence}
                  />
                </Suspense>
              )
            }
          />
        </>
      )}
    </QueryGate>
  );
}
