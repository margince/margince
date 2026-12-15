// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import type { components } from "../../api/schema";
import { ActionRow } from "../../design-system/actionrow";
import { Button } from "../../design-system/atoms";
import { useClipboardCopy } from "../../design-system/clipboardcopy";
import { DataTable } from "../../design-system/datatable";
import { FilterPills } from "../../design-system/filterpills";
import { Panel, PanelBody } from "../../design-system/panel";
import { QueryGate } from "../../design-system/querystates";
import {
  formatDateTime,
  formatNumber,
  identifierNumber,
} from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCan } from "../../lib/capability";
import { labelFor } from "../../lib/labelfor";
import {
  healthSectionForSource,
  healthSourceForSection,
} from "../../lib/systemhealthlinks";
import { replaceDial, useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { AutomaticWorkHealthCard } from "./automaticworkhealth";
import { CaptureHealthCard } from "./capturehealth";
import { DataTasksHealthCard } from "./datataskshealth";
import { EmbedReindexCard } from "./embedreindex";
import { ExtensionIngestHealthCard } from "./extingesthealth";
import { JobHealthCard } from "./jobhealth";
import { jobKindNameKey } from "./jobkinds";
import { ProviderHealthCard } from "./providerhealth";
import { RecoveryHealthCard } from "./recoveryhealth";
import { healthSourceLabels } from "./systemhealth.copy";
import { useJobHistory } from "./systemhealth.queries";
import { jobRunEvidence } from "./systemhealth.report";
import { FindingPanel } from "./systemhealthfinding";
import { VacuumHealthCard } from "./vacuumhealth";

type Report = components["schemas"]["SystemHealth"];
type State = "retryable" | "discarded" | "cancelled";
const jobStateLabels: Readonly<Record<State, MessageKey>> = {
  retryable: "jobs.state.retryable",
  discarded: "jobs.state.discarded",
  cancelled: "jobs.state.cancelled",
};

function jobState(value: string | undefined): State | undefined {
  return value === "retryable" || value === "discarded" || value === "cancelled"
    ? value
    : undefined;
}

export default function SystemHealthDiagnostics({
  report,
}: Readonly<{ report: Report }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [params, setParams] = useUrlParams();
  const requested = healthSourceForSection(params.get("section"));
  const allowed = report.sources.filter((s) => s.availability !== "withheld");
  const source = allowed.some((s) => s.id === requested)
    ? requested
    : (allowed[0]?.id ?? "none");
  const related = report.findings.filter(
    (f) => f.source === source && f.requires_action,
  );
  const selected = related.find((f) => f.id === params.get("finding"));
  const clearFinding = () => {
    const next = new Map(params);
    for (const key of ["finding", "kind", "state"]) next.delete(key);
    setParams(next);
  };
  return (
    <>
      <FilterPills
        label={t("health.capabilities")}
        value={source ?? "none"}
        onChange={(value) => {
          const next = new Map(params);
          next.set("section", healthSectionForSource(value) ?? "");
          for (const key of ["finding", "kind", "state"]) next.delete(key);
          setParams(next);
        }}
        pills={report.sources
          .filter((s) => s.availability !== "withheld")
          .map((s) => ({
            value: s.id,
            label: t(healthSourceLabels[s.id] ?? "health.unknown"),
          }))}
      />
      {selected && related.length > 1 && (
        <ActionRow>
          <p>
            {plural("health.filteredFinding", related.length, {
              count: formatNumber(related.length, locale),
            })}
          </p>
          <Button onClick={clearFinding}>{t("health.showAllFindings")}</Button>
        </ActionRow>
      )}
      {(selected ? [selected] : related).map((f) => (
        <FindingPanel key={f.id} finding={f} detail />
      ))}
      {/* Keyed, so a state pill that reorders the two moves the history
          rather than remounting it, and its window stays. */}
      {source === "jobs" &&
        (params.get("state") === "discarded" ? (
          <>
            <JobHistory key="history" />
            <JobHealthCard key="card" showHistory={false} />
          </>
        ) : (
          <>
            <JobHealthCard key="card" showHistory={false} />
            <JobHistory key="history" />
          </>
        ))}
      {source === "capture" && <CaptureHealthCard />}
      {source === "intake" && <ExtensionIngestHealthCard />}
      {source === "recovery" && (
        <>
          <RecoveryHealthCard />
          <VacuumHealthCard />
        </>
      )}
      {source === "automatic" && <AutomaticWorkHealthCard />}
      {source === "providers" && <ProviderHealthCard />}
      {source === "search" && <EmbedReindexCard />}
      {source === "updates" && <DataTasksHealthCard />}
    </>
  );
}

function JobHistory() {
  const canSee = useCan("job_health", "read");
  return canSee ? <JobHistoryBody /> : null;
}

function JobHistoryBody() {
  const readerZone = useViewerZone();
  const t = useT();
  const { locale } = useLocale();
  const [params] = useUrlParams();
  const state = jobState(params.get("state"));
  const kind = params.get("kind") || undefined;
  const [days, setDays] = useState(7);
  // A page of runs belongs to the filters it was read under, so Back to other
  // filters starts on their first page.
  const filters = JSON.stringify([state, days, kind]);
  const [page, setPage] = useState<{ filters: string; cursor?: string }>({
    filters,
  });
  const cursor = page.filters === filters ? page.cursor : undefined;
  const setCursor = (next: string | undefined) =>
    setPage({ filters, cursor: next });
  const query = useJobHistory({ state, days, kind }, cursor);
  return (
    <Panel title={t("health.history")}>
      <PanelBody>
        <QueryGate query={query} pendingLabel={t("health.history")}>
          {(report) => (
            <>
              {report.runs[0] && (
                <>
                  <p className="t-caption">
                    {t("health.recordedRun", {
                      id:
                        report.runs[0].job_id === undefined
                          ? t("health.unknown")
                          : identifierNumber(report.runs[0].job_id),
                      time: formatDateTime(
                        report.runs[0].failed_at,
                        locale,
                        readerZone,
                      ),
                      state: t(labelFor(jobStateLabels, report.runs[0].state)),
                    })}
                  </p>
                  <p>
                    <strong>{report.runs[0].reason}</strong>{" "}
                    {report.runs[0].remedy}
                  </p>
                </>
              )}

              <p>{t("health.historyCoverage")}</p>
              <p>{t("health.historyWindow")}</p>
              <FilterPills
                value={state ?? "all"}
                onChange={(value) => replaceDial("state", jobState(value))}
                label={t("jobs.col.state")}
                pills={[
                  { value: "all", label: t("health.all") },
                  { value: "retryable", label: t("jobs.state.retryable") },
                  { value: "discarded", label: t("jobs.state.discarded") },
                  { value: "cancelled", label: t("jobs.state.cancelled") },
                ]}
              />
              <FilterPills
                value={days === 1 ? "1" : "7"}
                onChange={(value) => setDays(Number(value))}
                label={t("health.window")}
                pills={[
                  { value: "1", label: t("health.oneDay") },
                  { value: "7", label: t("health.sevenDays") },
                ]}
              />
              <p className="t-caption">
                {t("systemHealth.asOf", {
                  time: formatDateTime(report.observed_at, locale, readerZone),
                })}
              </p>
              {report.population_may_have_changed && (
                <p role="status">{t("health.historyChanged")}</p>
              )}
              <DataTable
                label={t("health.groups")}
                rows={report.groups}
                rowKey={(g) => JSON.stringify([g.kind, g.state, g.fleet_wide])}
                columns={[
                  {
                    key: "kind",
                    header: t("jobs.col.job"),
                    render: (g) => {
                      const key = jobKindNameKey(g.kind);
                      return key ? t(key) : g.kind;
                    },
                  },
                  {
                    key: "scope",
                    header: t("health.scope"),
                    render: (g) =>
                      t(
                        g.fleet_wide
                          ? "health.sharedScope"
                          : "health.workspaceScope",
                      ),
                  },
                  {
                    key: "state",
                    header: t("jobs.col.state"),
                    render: (g) => t(labelFor(jobStateLabels, g.state)),
                  },
                  {
                    key: "count",
                    header: t("health.unit.runs"),
                    render: (g) => formatNumber(g.count, locale),
                  },
                  {
                    key: "first",
                    header: t("health.firstObserved"),
                    render: (group) =>
                      formatDateTime(group.first_at, locale, readerZone),
                  },
                  {
                    key: "open",
                    header: t("health.inspect"),
                    render: (g) => (
                      <Button onClick={() => replaceDial("kind", g.kind)}>
                        {t("health.inspect")}
                      </Button>
                    ),
                  },
                ]}
              />
              {kind && (
                <Button onClick={() => replaceDial("kind", undefined)}>
                  {t("health.all")}
                </Button>
              )}
              <DataTable
                label={t("jobs.failures")}
                fold
                rows={report.runs}
                rowKey={(run) => String(run.job_id)}
                columns={[
                  {
                    key: "id",
                    header: t("jobs.col.jobId"),
                    render: (run) =>
                      run.job_id === undefined
                        ? null
                        : identifierNumber(run.job_id),
                  },
                  {
                    key: "kind",
                    header: t("jobs.col.job"),
                    render: (run) => {
                      const key = jobKindNameKey(run.kind);
                      return key ? t(key) : run.kind;
                    },
                  },
                  {
                    key: "reason",
                    header: t("jobs.col.reason"),
                    render: (run) => run.reason,
                  },
                  {
                    key: "attempt",
                    header: t("jobs.col.attempt"),
                    render: (run) =>
                      `${formatNumber(run.attempt, locale)} / ${formatNumber(run.max_attempts, locale)}`,
                  },
                  {
                    key: "copy",
                    header: t("health.copy"),
                    render: (run) => (
                      <JobRunCopy run={run} observedAt={report.observed_at} />
                    ),
                  },
                  {
                    key: "at",
                    header: t("jobs.col.failedAt"),
                    render: (run) =>
                      formatDateTime(run.failed_at, locale, readerZone),
                  },
                ]}
              />
              <ActionRow>
                <Button
                  onClick={() => {
                    if (cursor === undefined)
                      return query.refetch({ cancelRefetch: false });
                    setCursor(undefined);
                  }}
                >
                  {t("health.refresh")}
                </Button>
                {report.has_more && (
                  <Button onClick={() => setCursor(report.next_cursor)}>
                    {t("health.nextPage")}
                  </Button>
                )}
              </ActionRow>
            </>
          )}
        </QueryGate>
      </PanelBody>
    </Panel>
  );
}

function JobRunCopy({
  run,
  observedAt,
}: Readonly<{ run: components["schemas"]["JobFailure"]; observedAt: string }>) {
  const t = useT();
  const text = JSON.stringify(
    { observed_at: observedAt, ...jobRunEvidence(run) },
    null,
    2,
  );
  const copy = useClipboardCopy(text, {
    copy: t("health.copy"),
    copied: t("health.copied"),
    remedy: t("health.copyRemedy"),
  });
  return (
    <>
      <Button onClick={copy.copy}>{copy.label}</Button>
      {copy.notice}
    </>
  );
}
