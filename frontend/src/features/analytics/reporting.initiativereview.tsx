// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Heading } from "../../design-system/heading";
import {
  formatAnalyticsMoney,
  formatAnalyticsNumber,
} from "../../format/format";
import { sumMinor } from "../../format/minorsum";
import { useLocale, useT } from "../../i18n";
import { analyticsSectionHref } from "../../lib/analytics.address";
import { useUrlParams } from "../../lib/urlstate";
import { useAnalyticsContext } from "./analytics.context";
import type { Goal, Members } from "./reporting.initiativegoal";
import { MembersTable } from "./reporting.initiativemembers";
import { initiativeDials } from "./reporting.initiatives";
import type { SalesInitiative } from "./reporting.initiatives.queries";
import { useMetricNames } from "./reporting.queries";

// The initiative drawer's last step: what launching it will enrol and measure.
export function Review({
  initiative,
  goal,
  members,
}: Readonly<{
  initiative: SalesInitiative;
  goal: Goal;
  members: Members | undefined;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const [params] = useUrlParams();
  const metricName = useMetricNames();
  // The amount waits for the base currency: Intl refuses a blank code.
  const currency = useAnalyticsContext().data?.base_currency;
  const metricLabel = metricName(goal.objective);
  const value = sumMinor(
    (members?.data ?? [])
      .filter((member) => member.included && member.record_type === "deal")
      .map((member) => member.amount_minor_base ?? 0),
  );
  return (
    <>
      <Heading size="small" as="h3">
        {metricLabel}
      </Heading>
      <p>
        {goal.target.trim() === ""
          ? t("reporting.trackingOnlyVerdict")
          : t("reporting.targetBy", {
              target: goal.target,
              deadline: goal.deadline,
            })}
      </p>
      {members && (
        <p>
          {t("reporting.memberCounts", {
            leads: formatAnalyticsNumber(members.leads, locale),
            deals: formatAnalyticsNumber(members.deals, locale),
            companies: formatAnalyticsNumber(members.companies, locale),
          })}
          {currency && (
            <>
              {" · "}
              {t("reporting.knownDealValue", {
                value:
                  value === undefined
                    ? t("format.tooLargeExact")
                    : formatAnalyticsMoney(value, currency, locale),
              })}
            </>
          )}
          {members.truncated && ` ${t("reporting.membersTruncated")}`}
        </p>
      )}
      <p className="t-caption">{t("reporting.baselineNote")}</p>
      <p className="t-caption">
        {goal.includeFuture
          ? t("reporting.futureJoins")
          : t("reporting.futureStays")}
      </p>
      {members && (
        <MembersTable
          members={{
            ...members,
            data: members.data.filter((member) => member.included),
          }}
          excludedSet={new Set()}
          onToggle={() => {}}
        />
      )}
      <p className="t-caption">
        {t("reporting.reviewAfterLaunch")}{" "}
        <a
          href={analyticsSectionHref(
            "overview",
            initiativeDials(params, initiative.id),
          )}
        >
          {initiative.name}
        </a>
      </p>
    </>
  );
}
