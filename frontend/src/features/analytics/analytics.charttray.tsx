// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { StatCard } from "../../design-system/atoms";
import { Panel } from "../../design-system/panel";
import { StatStrip } from "../../design-system/statstrip";
import { type Locale, useT } from "../../i18n";
import { replaceDial, useUrlParams } from "../../lib/urlstate";
import { type ReportingChart, reportingCompactAmount } from "./reporting.model";

/** One chart of a tray: the tab that names it, and the chart it shows. */
export type TrayItem = Readonly<{
  // Its value in the `chart` dial.
  key: string;
  label: string;
  value: string;
  detail?: ReactNode;
  glyph?: ReactNode;
  panel: ReactNode;
}>;

// The shown tab is in the address, so Back from a door at the chart's foot
// returns to the same tab. The first tab is the dial's default.
const CHART_DIAL = "chart";

/**
 * An Analytics tab's charts as one tray of tabs over a single chart panel.
 * Each tab names its chart, the figure that heads it and a small drawing of
 * it. One chart alone is drawn without a tray. On a phone the tray folds to
 * one column by its own rule. A tab takes no narrow shape, which would move
 * its switch off the cell.
 */
export function ChartTray({ items }: Readonly<{ items: readonly TrayItem[] }>) {
  const t = useT();
  const [params] = useUrlParams();
  const [first] = items;
  if (!first) return null;
  const shown = items.find((item) => item.key === params.get(CHART_DIAL));
  const current = shown ?? first;
  return (
    <>
      {items.length > 1 && (
        <StatStrip label={t("analytics.overview.chartTabs")} density="tray">
          {items.map((item) => (
            <StatCard
              key={item.key}
              label={item.label}
              value={item.value}
              detail={item.detail}
              glyph={item.glyph}
              opens="chart"
              pressed={item === current}
              onOpen={() =>
                replaceDial(CHART_DIAL, item === first ? undefined : item.key)
              }
            />
          ))}
        </StatStrip>
      )}
      <Panel
        className={
          items.length > 1
            ? "analytics-tray-surface analytics-tray-tabbed"
            : "analytics-tray-surface"
        }
      >
        {current.panel}
      </Panel>
    </>
  );
}

/**
 * A tab's figure for a chart of parts: the part that leads it, and its
 * amount. Picking the largest point compares the server's values; nothing is
 * summed.
 */
export function leadFigure(
  chart: ReportingChart,
  currency: string,
  locale: Locale,
): Readonly<{ value: string; detail?: string }> {
  const lead = chart.points.reduce<
    ReportingChart["points"][number] | undefined
  >(
    (best, point) =>
      (point.value ?? 0) > (best?.value ?? Number.NEGATIVE_INFINITY)
        ? point
        : best,
    undefined,
  );
  if (!lead) return { value: "—" };
  return {
    value: lead.label,
    detail: reportingCompactAmount(
      lead.value ?? undefined,
      chart.unit,
      currency,
      locale,
    ),
  };
}
