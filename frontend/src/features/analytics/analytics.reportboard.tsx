// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type Locale, useT } from "../../i18n";
import type { Stage } from "./analytics.cells";
import { type AnalyticsScope, scopeKey } from "./analytics.context";
import { type CardKey, ReportCard, reportFrame } from "./analytics.reports";
import { useReportRun } from "./analytics.reports.queries";
import "./analytics.css";

// A section's report cards in the Analytics grammar: one column of reports,
// or the tables beside the short list that reads against them. The page says
// once when its figures were cut; a card repeats it only if its own differs.
export function ReportBoard({
  reports,
  stages,
  locale,
  scope,
  note,
}: Readonly<{
  reports: readonly CardKey[];
  stages: readonly Stage[];
  locale: Locale;
  scope?: AnalyticsScope;
  // One sentence about every report on the board, set before the stamp.
  note?: string;
}>) {
  const [first] = reports;
  // The first report's own run, read under the key its card reads, so the
  // page's stamp costs no request of its own.
  const lead = useReportRun(first ?? "pipeline-current", scope, first != null);
  const t = useT();
  const frame = reportFrame(lead.data, t, locale);
  if (!first) return null;
  // Keyed by scope too, so an open explanation never outlives the records it
  // explains.
  const card = (report: CardKey) => (
    <ReportCard
      key={scope ? `${report}:${scopeKey(scope)}` : report}
      report={report}
      stages={stages}
      locale={locale}
      scope={scope}
      pageFrame={frame}
    />
  );
  const side = reports.filter((report) => SIDE_REPORTS.has(report));
  const main = reports.filter((report) => !SIDE_REPORTS.has(report));
  // Beside a short list, the tables before the widest stack to its height.
  const stacked = side.length > 0 ? main.slice(0, -1) : main;
  const rest = side.length > 0 ? main.slice(-1) : [];
  return (
    <div className="analytics-review">
      {(note || frame) && (
        <p className="t-caption analytics-board-stamp">
          {[note, frame].filter(Boolean).join(" ")}
        </p>
      )}
      {side.length > 0 ? (
        <div className="analytics-lead-row-top">
          <div className="analytics-review-stack">{stacked.map(card)}</div>
          {side.map(card)}
        </div>
      ) : (
        stacked.map(card)
      )}
      {rest.map(card)}
    </div>
  );
}

// Short lists that read beside the tables. The probability bands read under
// the pipeline tables instead, where five bands sit in one row.
const SIDE_REPORTS: ReadonlySet<CardKey> = new Set(["projects-gone-quiet"]);
