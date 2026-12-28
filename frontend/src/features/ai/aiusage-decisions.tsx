// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { EmptyState, StatCard } from "../../design-system/atoms";
import { CellStack } from "../../design-system/cellstack";
import { DataTable, type DataTableColumn } from "../../design-system/datatable";
import { PanelBody, PanelGroupHead } from "../../design-system/panel";
import { Popover } from "../../design-system/popover";
import { StatStrip } from "../../design-system/statstrip";
import { formatNumber, formatPercent } from "../../format/format";
import { type Locale, useLocale, useT } from "../../i18n";
import { DECIDE_PREMIUM_RUNG, DECIDE_RUNG } from "../../lib/ai-tier-label";
import { attemptReasonLabel } from "./ai-decision-labels";
import { TaskName } from "./ai-task-name";

type DecisionRate = components["schemas"]["AiDecisionSummary"];

// A task's fallback rate, and where the number comes from: a button that opens
// the reasons one per line, largest first, each under the reason label the call
// trace uses — so an operator reads the same words on both screens. A task that
// never fell back has nothing to explain, so its rate is plain text.
function FallbackRate({
  row,
  locale,
}: Readonly<{ row: DecisionRate; locale: Locale }>) {
  const t = useT();
  const shown = rate(fallbackCount(row.fallbacks), row.asked, locale);
  if (fallbackCount(row.fallbacks) === 0) return shown;
  return (
    <Popover
      className="evmark-trigger"
      label={
        <>
          <span aria-hidden>{shown}</span>
          <span className="sr-only">
            {t("aiusage.decisions.reasonsFor", { rate: shown })}
          </span>
        </>
      }
    >
      {fallbackLines(row.fallbacks, locale, t)}
    </Popover>
  );
}

function fallbackLines(
  fallbacks: DecisionRate["fallbacks"],
  locale: Locale,
  t: ReturnType<typeof useT>,
): ReactNode {
  // Ties break on the reason KEY, a machine word, so no locale orders them.
  const entries = Object.entries(fallbacks).sort(
    ([a, left], [b, right]) => right - left || (a < b ? -1 : a > b ? 1 : 0),
  );
  return (
    <CellStack>
      {entries.map(([reason, calls]) => (
        <span key={reason}>
          {attemptReasonLabel(reason, t)}: {formatNumber(calls, locale)}
        </span>
      ))}
    </CellStack>
  );
}

function fallbackCount(fallbacks: DecisionRate["fallbacks"]): number {
  return Object.values(fallbacks).reduce((sum, calls) => sum + calls, 0);
}

// A rate of nothing asked is no rate, and a 0% would state one.
function rate(part: number, whole: number, locale: Locale): string {
  return whole === 0 ? "—" : formatPercent(part / whole, locale);
}

type UsageLine =
  components["schemas"]["AiUsage"]["days"][number]["tasks"][number];
const privateMail = "mail_assessment";

// DecideMail returns undecided without a fallback. Only a separate review
// can spend on a language model.
function mailCounts(lines: readonly UsageLine[]) {
  let decisions = 0;
  let reviews = 0;
  let cached = 0;
  for (const line of lines) {
    if (line.task !== privateMail) continue;
    if (line.tier === DECIDE_RUNG || line.tier === DECIDE_PREMIUM_RUNG) {
      decisions += line.calls;
    } else {
      reviews += line.calls;
      cached += line.cached_hits ?? 0;
    }
  }
  return { decisions, reviews, cached };
}

// The decision model's pass and fallback rates per task. Each count is of
// logical calls, which the server reads from the call trace — the spend table's
// calls count attempts, and a decision that fell back is two of those.
export function DecisionSummary({
  decisions,
  usage = [],
  taskName,
  taskSummary,
}: Readonly<{
  decisions: DecisionRate[] | undefined;
  usage?: readonly UsageLine[];
  taskName: (task: string) => string;
  taskSummary: (task: string) => string | undefined;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const automatic = decisions?.filter((row) => row.task !== privateMail);
  const mailDecisions = decisions?.find((row) => row.task === privateMail);
  const mail = mailCounts(usage);
  const hasMail =
    mail.decisions + mail.reviews > 0 || (mailDecisions?.asked ?? 0) > 0;
  const columns: DataTableColumn<DecisionRate>[] = [
    {
      key: "task",
      header: t("aiusage.col.task"),
      grow: true,
      render: (r) => (
        <TaskName
          name={taskName(r.task)}
          task={r.task}
          summary={taskSummary(r.task)}
        />
      ),
    },
    {
      key: "asked",
      header: t("aiusage.decisions.col.asked"),
      align: "end",
      render: (r) => formatNumber(r.asked, locale),
    },
    {
      key: "pass",
      header: t("aiusage.decisions.col.passRate"),
      align: "end",
      render: (r) => rate(r.decided, r.asked, locale),
    },
    {
      key: "fallback",
      header: t("aiusage.decisions.col.fallbackRate"),
      align: "end",
      // From the fallbacks rather than asked minus decided: a consultation
      // that neither stood nor handed a reason on is neither, and folding it
      // into either rate would claim to know which it was.
      render: (r) => <FallbackRate row={r} locale={locale} />,
    },
  ];
  return (
    <>
      {automatic && (automatic.length > 0 || !hasMail) && (
        <>
          <PanelGroupHead title={t("aiTier.decide")} level="h3" />
          {automatic.length === 0 ? (
            <PanelBody>
              <EmptyState>{t("aiusage.decisions.empty")}</EmptyState>
            </PanelBody>
          ) : (
            <DataTable
              bleed
              stickyFirst
              label={t("aiTier.decide")}
              columns={columns}
              rows={automatic}
              rowKey={(row) => row.task}
            />
          )}
          <PanelBody>
            <p className="t-caption">{t("aiusage.decisions.note")}</p>
          </PanelBody>
        </>
      )}
      {hasMail && (
        <>
          <PanelGroupHead title={taskName(privateMail)} level="h3" />
          <PanelBody>
            <StatStrip density="compact" label={taskName(privateMail)}>
              <StatCard
                narrow="row"
                label={t("aiusage.mail.decisions")}
                value={formatNumber(mail.decisions, locale)}
              />
              {mailDecisions && (
                <StatCard
                  narrow="row"
                  label={t("aiusage.mail.answered")}
                  value={rate(
                    mailDecisions.decided,
                    mailDecisions.asked,
                    locale,
                  )}
                />
              )}
              <StatCard
                narrow="row"
                label={t("aiusage.mail.reviews")}
                value={formatNumber(mail.reviews, locale)}
              />
              <StatCard
                narrow="row"
                label={t("aiusage.mail.cached")}
                value={formatNumber(mail.cached, locale)}
              />
            </StatStrip>
            <p className="t-caption">{t("aiusage.mail.note")}</p>
          </PanelBody>
        </>
      )}
    </>
  );
}
