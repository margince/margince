// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Locale } from "../../i18n";
import type { Stage } from "./analytics.cells";
import { type AnalyticsScope, scopeKey } from "./analytics.context";
import { type CardKey, ReportCard } from "./analytics.reports";
import "./analytics.css";

// A section's report cards in the Analytics grammar: the tables lead beside
// the short list that reads against them, and the widest closes the page.
export function ReportBoard({
  reports,
  stages,
  locale,
  scope,
}: Readonly<{
  reports: readonly CardKey[];
  stages: readonly Stage[];
  locale: Locale;
  scope?: AnalyticsScope;
}>) {
  if (reports.length === 0) return null;
  // Keyed by scope too, so an open explanation never outlives the records it
  // explains.
  const card = (report: CardKey) => (
    <ReportCard
      key={scope ? `${report}:${scopeKey(scope)}` : report}
      report={report}
      stages={stages}
      locale={locale}
      scope={scope}
    />
  );
  const side = reports.filter((report) => SIDE_REPORTS.has(report));
  const main = reports.filter((report) => !SIDE_REPORTS.has(report));
  // Beside a short list, the tables before the widest stack to its height.
  const lead = side.length > 0 ? main.slice(0, -1) : main;
  const rest = side.length > 0 ? main.slice(-1) : [];
  return (
    <div className="analytics-review">
      <div className="analytics-lead-row-top">
        <div className="analytics-review-stack">{lead.map(card)}</div>
        {side.map(card)}
      </div>
      {rest.map(card)}
    </div>
  );
}

// Short lists that read beside the tables: the probability bands, and the
// projects to chase. Wider tables take the page's width, where columns fit.
const SIDE_REPORTS: ReadonlySet<CardKey> = new Set([
  "forecast",
  "projects-gone-quiet",
]);
