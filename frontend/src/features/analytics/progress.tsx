// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { MeasurableRosterState, useMeasurableScopes } from "./measurablescopes";
import "./progress.css";
import { useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Field, SegmentedControl } from "../../design-system/atoms";
import { FilterBar } from "../../design-system/filterbar";
import { Panel, PanelBody } from "../../design-system/panel";
import { QueryGate } from "../../design-system/querystates";
import { Select } from "../../design-system/select";
import { calendarDay } from "../../format/calendarday";
import {
  formatDateTime,
  formatNumber,
  identifierNumber,
  monthName,
} from "../../format/format";
import { zoneLabelAt } from "../../format/timezone";
import { type Translator, useLocale, useT } from "../../i18n";
import { analyticsSectionHref } from "../../lib/analytics.address";
import { routeHash } from "../../lib/router";
import { hashWithParams, replaceDial, useUrlParams } from "../../lib/urlstate";
import { isUuid } from "../../lib/uuid";
import { AnalyticsBoard, AnalyticsSheet } from "./analytics.board";
import {
  type AnalyticsScope,
  scopeKey,
  scopeName,
  useAnalyticsContext,
} from "./analytics.context";
import {
  type ProgressAsk,
  periodLabel,
  type SalesProgress,
  useSalesProgress,
} from "./progress.queries";
import { goalText, ProgressReadings, ProgressResult } from "./progress.result";
import { ProgressScenarios, ProgressSummary } from "./progress.summary";
import { ProgressMembers, ProgressMonths } from "./progress.tables";
import { ProgressWork } from "./progress.work";
import { ReportingEvidenceDrawer } from "./reporting.evidence";
import type { ReportingEvidenceRef } from "./reporting.model";

type Period = ProgressAsk["period"];
const PERIODS: readonly Period[] = ["month", "year"];

// The populations Progress reads: one team member, or one team inside the
// reader's own record access. A workspace or a manager's whole set has no
// single goal to compare against, and the server refuses any other team.
function progressScopes(scopes: readonly AnalyticsScope[]): AnalyticsScope[] {
  return scopes.filter(
    (scope) =>
      scope.kind === "owner" ||
      (scope.kind === "team" && scope.measurable !== false),
  );
}

// A team row opens one seller, whom the offer does not list. The server still
// decides whether the reader may see that seller.
function sellerFromKey(key: string | undefined): AnalyticsScope | undefined {
  const id = key?.startsWith("owner:") ? key.slice("owner:".length) : "";
  return isUuid(id) ? { kind: "owner", id, label: "" } : undefined;
}

function readDials(params: ReadonlyMap<string, string>, now: Date) {
  const period: Period = params.get("period") === "year" ? "year" : "month";
  const year = Number(params.get("year")) || now.getFullYear();
  const month = Number(params.get("month")) || now.getMonth() + 1;
  return { period, year, month: Math.min(Math.max(month, 1), 12) };
}

/**
 * My progress and Team progress: closed revenue against the sales goal for one
 * month or year. Every figure is Analytics' own reading, opened to its records.
 */
export function ProgressScreen() {
  const t = useT();
  const { locale } = useLocale();
  const [params] = useUrlParams();
  const [now] = useState(() => new Date());
  const context = useAnalyticsContext();
  const dials = readDials(params, now);
  const measurable = useMeasurableScopes(
    progressScopes(context.data?.allowed_scopes ?? []),
    dials.year,
    context.isSuccess,
  );
  const scopes = measurable.scopes;
  const named =
    scopes.find((scope) => scopeKey(scope) === params.get("scope")) ??
    sellerFromKey(params.get("scope"));
  const defaultScope =
    context.data?.default_scope.kind === "owner"
      ? undefined
      : scopes.find((scope) => scope.kind === "team");
  const scope = named ?? defaultScope;
  const ask: ProgressAsk = {
    ...dials,
    scope:
      scope?.id && (scope.kind === "owner" || scope.kind === "team")
        ? { kind: scope.kind, id: scope.id }
        : undefined,
  };
  const progress = useSalesProgress(ask);
  const years = Array.from(
    { length: 5 },
    (_, index) => now.getFullYear() + 1 - index,
  );
  return (
    <div className="wrap progress-page page-pane">
      <FilterBar
        label={t("progress.controls")}
        actions={
          <AppLink className="btn btn-ghost" href={goalsHref(ask)}>
            {t("progress.viewGoals")}
          </AppLink>
        }
        caption={
          progress.data &&
          t("progress.figuresUpTo", {
            cutoff: formatDateTime(
              progress.data.cutoff,
              locale,
              progress.data.timezone,
            ),
            zone: zoneLabelAt(
              progress.data.cutoff,
              progress.data.timezone,
              locale,
            ),
          })
        }
      >
        <SegmentedControl
          label={t("progress.period")}
          options={PERIODS}
          value={dials.period}
          labels={{ month: t("progress.monthly"), year: t("progress.yearly") }}
          onChange={(next) => replaceDial("period", next)}
        />
        {dials.period === "month" && (
          <Field label={t("progress.month")}>
            {(field) => (
              <Select
                {...field}
                options={Array.from({ length: 12 }, (_, index) => ({
                  value: String(index + 1),
                  label: monthName(index + 1, locale),
                }))}
                value={identifierNumber(dials.month)}
                onChange={(next) => replaceDial("month", next)}
              />
            )}
          </Field>
        )}
        <Field label={t("progress.year")}>
          {(field) => (
            <Select
              {...field}
              options={years.map((year) => ({
                value: String(year),
                label: identifierNumber(year),
              }))}
              value={identifierNumber(dials.year)}
              onChange={(next) => replaceDial("year", next)}
            />
          )}
        </Field>
        {scopes.length > 1 && (
          <Field label={t("progress.scope")}>
            {(field) => (
              <Select
                {...field}
                options={scopeOptions(scopes, named, progress.data, t)}
                value={
                  scope
                    ? scopeKey(scope)
                    : scopeKey(context.data?.default_scope ?? { kind: "owner" })
                }
                onChange={(next) => replaceDial("scope", next)}
              />
            )}
          </Field>
        )}
      </FilterBar>
      <MeasurableRosterState read={measurable} />
      <QueryGate query={progress} pendingLabel={t("progress.reading")}>
        {(data) => <ProgressBody progress={data} />}
      </QueryGate>
    </div>
  );
}

// A seller opened from a team row joins the picker under the name the
// progress answer carries, so the control shows who is being read.
function scopeOptions(
  scopes: readonly AnalyticsScope[],
  named: AnalyticsScope | undefined,
  progress: SalesProgress | undefined,
  t: Translator,
) {
  const options = scopes.map((each) => ({
    value: scopeKey(each),
    label: scopeName(each, t) ?? "",
  }));
  if (named && !options.some((each) => each.value === scopeKey(named)))
    options.push({
      value: scopeKey(named),
      label: (progress && scopeName(progress.scope, t)) ?? "",
    });
  return options;
}

// Sales goals opens on the same year, and on the seller being read.
function goalsHref(ask: ProgressAsk): string {
  const dials = new Map([["year", String(ask.year)]]);
  if (ask.scope?.kind === "owner") dials.set("seller", ask.scope.id);
  return hashWithParams(routeHash({ screen: "goals" }), dials);
}

function ProgressBody({ progress }: Readonly<{ progress: SalesProgress }>) {
  const t = useT();
  const [evidence, setEvidence] = useState<{
    reference: ReportingEvidenceRef;
    title?: string;
  } | null>(null);
  const open = progress.evaluation
    ? (reference: ReportingEvidenceRef, title?: string) =>
        setEvidence({ reference, title })
    : undefined;
  const team = progress.scope.kind === "team";
  return (
    <>
      <AnalyticsBoard
        main={
          <AnalyticsSheet>
            <ProgressResult
              progress={progress}
              onEvidence={open}
              goalsHref={goalsHref(askOf(progress))}
            />
            <ProgressScenarios progress={progress} />
            <ProgressReadings progress={progress} onEvidence={open} />
            {team && <ProgressMembers progress={progress} />}
            <ProgressWork progress={progress} />
            <ProgressMonths progress={progress} />
          </AnalyticsSheet>
        }
        rail={
          <>
            <ProgressSummary ask={askOf(progress)} progress={progress} />
            <ProgressGoalBasis progress={progress} />
          </>
        }
        railLabel={t("progress.rail")}
      />
      {evidence && progress.evaluation && (
        <ReportingEvidenceDrawer
          evaluation={progress.evaluation}
          reference={evidence.reference}
          title={evidence.title}
          onClose={() => setEvidence(null)}
        />
      )}
    </>
  );
}

// The question a reading answered, to open another screen on the same one.
function askOf(progress: SalesProgress): ProgressAsk {
  const { scope, period } = progress;
  return {
    period: period.kind === "year" ? "year" : "month",
    year: period.year,
    month: period.month ?? 1,
    scope:
      scope.id && (scope.kind === "owner" || scope.kind === "team")
        ? { kind: scope.kind, id: scope.id }
        : undefined,
  };
}

// Analytics Performance on the same team member or team and the days the
// reading counts, which the answer carries. A year may start before 1 January.
// Progress counts every pipeline, so the door asks for all of them. Analytics
// reads twelve months at most, so a longer window has no door.
function analyticsDials(progress: SalesProgress): Map<string, string> | null {
  const { start_at, end_at } = progress.horizon;
  const [start, end] = [new Date(start_at), new Date(end_at)];
  if (end.getTime() - start.getTime() > MAX_ANALYTICS_SPAN_MS) return null;
  const dials = new Map<string, string>([
    ["period", "custom"],
    ["pipeline", "all"],
    ["from", calendarDay(start, progress.timezone)],
    // The horizon ends on the next period's first day, which is outside.
    ["through", dayBefore(calendarDay(end, progress.timezone))],
  ]);
  const { scope } = askOf(progress);
  if (scope) dials.set("scope", `${scope.kind}:${scope.id}`);
  return dials;
}

function dayBefore(day: string): string {
  const before = new Date(`${day}T00:00:00Z`);
  before.setUTCDate(before.getUTCDate() - 1);
  return before.toISOString().slice(0, 10);
}

// Twelve months at their longest, with the day a leap year adds.
const MAX_ANALYTICS_SPAN_MS = 366 * 24 * 60 * 60 * 1000;

// The goal the reading stands against, what counts towards it, and the door
// to the Analytics view behind the figure.
function ProgressGoalBasis({
  progress,
}: Readonly<{ progress: SalesProgress }>) {
  const t = useT();
  const { locale } = useLocale();
  const { goal, currency } = progress;
  // Analytics opens only a scope it offers this reader. A team member opened
  // from a team row may not be one, so the door is left out for them.
  const offered = useAnalyticsContext().data?.allowed_scopes.some(
    (scope) => scopeKey(scope) === scopeKey(progress.scope),
  );
  const dials = analyticsDials(progress);
  return (
    <Panel
      title={t("progress.goal")}
      flatHead
      footer={
        offered &&
        dials && (
          <AppLink
            className="btn btn-link"
            href={analyticsSectionHref("performance", dials)}
          >
            {t("progress.openInAnalytics")}
          </AppLink>
        )
      }
    >
      <PanelBody>
        <dl className="progress-basis">
          {goal.status !== "missing" && (
            <div>
              <dt>
                {t("progress.goalFor", {
                  period: periodLabel(progress.period, locale),
                })}
              </dt>
              <dd className="t-num">{goalText(goal, currency, locale, t)}</dd>
            </div>
          )}
          <div>
            <dt>{t("progress.goalMonths")}</dt>
            <dd className="t-num">
              {t("progress.goalMonthsSet", {
                set: formatNumber(goal.months_set, locale),
                needed: formatNumber(goal.months_needed, locale),
              })}
            </dd>
          </div>
        </dl>
        <p className="t-caption progress-definition">
          {t("progress.definition")}
        </p>
      </PanelBody>
    </Panel>
  );
}
