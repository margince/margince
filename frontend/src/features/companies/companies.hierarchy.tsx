import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { CoverageNote, PartialMark } from "../../components/partialmark";
import { EmptyState } from "../../design-system/atoms";
import { Panel, PanelBody } from "../../design-system/panel";
import { QueryStates } from "../../design-system/querystates";
import { StatCard } from "../../design-system/statcard";
import { StatStrip } from "../../design-system/statstrip";
import {
  formatDateTimeAbbrev,
  formatMoneyWhole,
  formatNumber,
} from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { coverageOfWire, hasGap } from "../../lib/moneycoverage";
import { throwProblem } from "../../lib/problem";
import {
  periodWords,
  type RollupPeriod,
  RollupPeriodControl,
  rollupQuery,
} from "./companies.hierarchy.period";
import "./companies.hierarchy.css";

type CompanyHierarchyRollup = components["schemas"]["CompanyHierarchyRollup"];

// One missing exchange rate refuses the whole read. It has a sentence of its
// own, because a retry cannot help.
class FxUnavailableError extends Error {}

function useRollup(companyId: string, period: RollupPeriod | null) {
  return useQuery({
    queryKey: ["rollup", companyId, period],
    queryFn: () => fetchHierarchyRollup(companyId, period),
    // The figures on screen hold until the picked period answers.
    placeholderData: period ? keepPreviousData : undefined,
  });
}

async function fetchHierarchyRollup(
  companyId: string,
  period: RollupPeriod | null,
): Promise<CompanyHierarchyRollup> {
  const { data, error } = await api.GET("/companies/{id}/hierarchy-rollup", {
    params: { path: { id: companyId }, query: rollupQuery(period) },
  });
  if (error) {
    if (error.code === "fx_rate_unavailable") {
      throw new FxUnavailableError();
    }
    throwProblem(error);
  }
  return data;
}

/**
 * What a company and the companies under it are worth together. It draws
 * nothing for a company alone, and nothing until the read says which it is.
 */
export function GroupTotalsPanel({
  companyId,
}: Readonly<{ companyId: string }>) {
  const t = useT();
  const [period, setPeriod] = useState<RollupPeriod | null>(null);
  const underWay = useRollup(companyId, null);
  const chosen = useRollup(companyId, period);
  const title = t("co.groupTotals.title");
  // The answer for the default period says whether this is a group at all.
  // It also keeps the period control on screen when a picked period fails.
  const known = chosen.data ?? underWay.data;
  if (!known) {
    return underWay.isError ? (
      <Panel title={title}>
        <PanelBody>
          <RollupFailure query={underWay} />
        </PanelBody>
      </Panel>
    ) : null;
  }
  if (known.aggregated_account_count < 2) {
    return null;
  }
  return (
    <Panel
      title={title}
      titleAction={
        <div className="co-group-period">
          <RollupPeriodControl
            rollup={known}
            period={period}
            loading={chosen.isPlaceholderData}
            onChange={setPeriod}
          />
        </div>
      }
    >
      {chosen.isError && !chosen.data ? (
        <PanelBody>
          <RollupFailure query={chosen} />
        </PanelBody>
      ) : (
        <GroupFigures rollup={known} />
      )}
    </Panel>
  );
}

function RollupFailure({
  query,
}: Readonly<{ query: ReturnType<typeof useRollup> }>) {
  const t = useT();
  if (query.error instanceof FxUnavailableError) {
    return <EmptyState>{t("rollup.fxUnavailable")}</EmptyState>;
  }
  return (
    <QueryStates query={query} pendingLabel={t("co.groupTotals.title")}>
      {null}
    </QueryStates>
  );
}

function GroupFigures({
  rollup,
}: Readonly<{ rollup: CompanyHierarchyRollup }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useCompanyZone();
  const won = rollup.closed_won_period;
  const coverage = coverageOfWire(rollup.closed_won_coverage);
  const hidden = rollup.restricted_excluded.length;
  // Money's fields are each optional on the wire, and a missing one is no zero.
  const money = (value: CompanyHierarchyRollup["weighted_pipeline"]) =>
    value.amount_minor != null && value.currency
      ? formatMoneyWhole(value.amount_minor, value.currency, locale)
      : "—";
  return (
    <>
      <StatStrip density="plate" className="co-group-figures">
        <StatCard
          label={t("rollup.weightedPipeline")}
          value={money(rollup.weighted_pipeline)}
        />
        <StatCard
          label={
            won.chosen
              ? t("rollup.wonIn", { period: periodWords(won.label, t) })
              : t("rollup.closedWon")
          }
          value={money(rollup.closed_won)}
          detail={
            hasGap(coverage) && (
              <>
                <PartialMark coverage={coverage} />{" "}
                <CoverageNote coverage={coverage} />
              </>
            )
          }
        />
        <StatCard
          label={t("rollup.activity30d")}
          value={formatNumber(rollup.activity_count_30d, locale)}
        />
        <StatCard
          label={t("rollup.accounts")}
          value={formatNumber(rollup.aggregated_account_count, locale)}
        />
      </StatStrip>
      <PanelBody>
        <p className="t-caption co-group-note">
          {hidden > 0 &&
            `${plural("co.groupTotals.hidden", hidden, {
              count: formatNumber(hidden, locale),
            })} `}
          {t("co.groupTotals.note", {
            period: periodWords(won.label, t),
            when: formatDateTimeAbbrev(rollup.computed_at, locale, zone),
          })}
        </p>
      </PanelBody>
    </>
  );
}
