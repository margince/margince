import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { EntityRef } from "../../components/entityref";
import { StatCard } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { Panel, PanelBody } from "../../design-system/panel";
import { SegmentBar } from "../../design-system/segmentbar";
import { StatStrip } from "../../design-system/statstrip";
import {
  formatAnalyticsMoney,
  formatAnalyticsMoneyOrAbsent,
  formatAnalyticsNumber,
  formatDateAbbrev,
  formatPercent,
} from "../../format/format";
import { addMinor } from "../../format/minorsum";
import { formatMoneyOrWord } from "../../format/moneyword";
import { type Locale, useT } from "../../i18n";
import {
  LandingCard,
  ModelRangeCard,
  RecordsLandingCard,
  rangeOf,
  SufficiencyCard,
} from "./analytics.forecast.landing";
import type { ForecastPeriod } from "./forecast.queries";
import "./analytics.css";

type Readings = components["schemas"]["ForecastReadings"];

// Compare the period forecast with won sales plus the Likely deals.
function callDetail(
  call: NonNullable<Readings["current_call"]>,
  readings: Readings,
  locale: Locale,
  t: ReturnType<typeof useT>,
): string {
  // The day the call was authored, in the period's own zone: a figure and the
  // date beside it are bucketed on one calendar.
  const date = formatDateAbbrev(call.created_at, locale, readings.timezone);
  const evidence = addMinor(readings.won_minor, readings.evidence_minor);
  const difference =
    evidence === undefined ? undefined : addMinor(call.amount_minor, -evidence);
  if (difference === undefined) {
    return t("format.someTooLargeExact");
  }
  if (difference === 0) {
    return t("forecast.currentCallDetailEven", { date });
  }
  const gap = formatMoneyOrWord(
    Math.abs(difference),
    readings.base_currency,
    locale,
    t("format.notForecast"),
    formatAnalyticsMoney,
  );
  return t(
    difference > 0
      ? "forecast.currentCallDetailOver"
      : "forecast.currentCallDetailUnder",
    { date, gap },
  );
}

// The call beside won plus Likely. A reader who may not see calls is told
// nothing about one, since "none submitted" would be a claim about it.
function answerSentence(
  readings: Readings,
  money: (minor: number) => string,
  t: ReturnType<typeof useT>,
): string {
  const sum = addMinor(readings.won_minor, readings.evidence_minor);
  const evidence = sum === undefined ? t("format.tooLargeExact") : money(sum);
  const call = readings.current_call;
  if (call) {
    return t("forecast.answerWithCall", {
      call: money(call.amount_minor),
      evidence,
    });
  }
  return readings.call_withheld
    ? t("forecast.answerCallWithheld", { evidence })
    : t("forecast.answerNoCall", { evidence });
}

// The answer, in one sentence and then in three readings. A shared view has no
// deals panel, so it passes no `onOpenDeals`.
export function ForecastAnswer({
  readings,
  locale,
  period,
  landingUnrecorded = false,
  onOpenDeals,
  landing = true,
  density,
  callHistory,
  lead = false,
}: Readonly<{
  readings: Readings;
  locale: Locale;
  period: ForecastPeriod;
  // A snapshot frozen before its landing was kept: the basis is unknown.
  landingUnrecorded?: boolean;
  onOpenDeals?: () => void;
  // False when the page places the landing readings elsewhere, beside these.
  landing?: boolean;
  density?: "plate";
  callHistory?: ReactNode;
  // The answer as a tab's lead figure, without the readings that follow it.
  lead?: boolean;
}>) {
  const t = useT();
  const currency = readings.base_currency;
  const money = (minor: number | null | undefined) =>
    formatAnalyticsMoneyOrAbsent(minor ?? null, currency, locale);
  const slot = (minor: number | null | undefined) =>
    formatMoneyOrWord(
      minor,
      currency,
      locale,
      t("format.notForecast"),
      formatAnalyticsMoney,
    );
  const call = readings.current_call;
  const sentence = answerSentence(readings, money, t);
  // A scope with deals and nothing due in the period reads €0 everywhere. The
  // usual cause is open deals with no expected close date, which no period
  // counts, so the page says so instead of leaving a manager with a bare zero.
  const nothingDue =
    readings.scope_holds_deals === true && readings.eligible_count === 0 ? (
      <p className="t-caption">{t("forecast.nothingDue")}</p>
    ) : null;
  // The call and the supported figure, and the gap between them. A reader
  // shown only one of the two has no way to tell which is ahead. The bar is the
  // same answer as one shape; won and Likely are disjoint, so they lie end to end.
  const answer = (
    <>
      <SegmentBar
        label={t("forecast.makeup")}
        parts={[
          {
            key: "won",
            label: t("forecast.alreadyWon"),
            value: readings.won_minor,
            amount: slot(readings.won_minor),
          },
          {
            key: "evidence",
            label: t("forecast.likely"),
            value: readings.evidence_minor,
            amount: slot(readings.evidence_minor),
          },
        ]}
        marker={
          call
            ? {
                key: "call",
                label: t("forecast.currentCall"),
                value: call.amount_minor,
                amount: slot(call.amount_minor),
              }
            : undefined
        }
      />
      {call && (
        <p className="t-caption">
          {callDetail(call, readings, locale, t)}
          {call.baseline === "unavailable" &&
            ` ${t("forecast.callHistoryUnavailable")}`}
        </p>
      )}
      {call && (
        <p className="t-caption">
          {t("forecast.callAuthor")}{" "}
          <EntityRef kind="user" id={call.author_id} />
        </p>
      )}
      {call?.note && <p>{call.note}</p>}
      {callHistory}
    </>
  );
  // The tab's lead: won plus Likely at display size, the sentence under it.
  if (lead) {
    const sum = addMinor(readings.won_minor, readings.evidence_minor);
    return (
      <>
        <p className="analytics-lead-label">{t("forecast.question")}</p>
        <p className="analytics-lead-row">
          <span className="analytics-lead-figure">
            {sum === undefined ? t("format.tooLargeExact") : money(sum)}
          </span>
        </p>
        <p className="analytics-lead-aside t-caption">{sentence}</p>
        {nothingDue}
        {answer}
      </>
    );
  }
  return (
    <>
      {/* The screen's own answer, so it is the screen's own section: the
          question as the panel's title and the answer as its body. */}
      <Panel title={t("forecast.question")}>
        <PanelBody>
          <p>{sentence}</p>
          {nothingDue}
          {answer}
        </PanelBody>
      </Panel>
      <AnswerReadings readings={readings} locale={locale} density={density} />
      {landing && (
        <ForecastLanding
          readings={readings}
          locale={locale}
          period={period}
          landingUnrecorded={landingUnrecorded}
          onOpenDeals={onOpenDeals}
          density={density}
        />
      )}
    </>
  );
}

/**
 * The two readings of the open deals, and the priced-deal gap when there is
 * one. Weighted is not a segment of the answer's bar: it counts the Likely
 * deals too, at their probability.
 */
export function AnswerReadings({
  readings,
  locale,
  density,
}: Readonly<{ readings: Readings; locale: Locale; density?: "plate" }>) {
  const t = useT();
  const currency = readings.base_currency;
  const money = (minor: number | null | undefined) =>
    formatAnalyticsMoneyOrAbsent(minor ?? null, currency, locale);
  const slot = (minor: number | null | undefined) =>
    formatMoneyOrWord(
      minor,
      currency,
      locale,
      t("format.notForecast"),
      formatAnalyticsMoney,
    );
  const threshold = formatPercent(readings.likely_threshold / 100, locale);
  return (
    <>
      <StatStrip density={density}>
        <StatCard
          narrow="row"
          label={t("forecast.likely")}
          value={slot(readings.evidence_minor)}
          detail={t("forecast.likely.help", { threshold })}
        />
        <StatCard
          narrow="row"
          label={t("forecast.weighted")}
          value={slot(readings.weighted_minor)}
          detail={
            <>
              <span>{t("forecast.weighted.help")}</span>
              <span>
                {t("forecast.bySource", {
                  stage: money(readings.by_source.stage.weighted_minor),
                  human: money(readings.by_source.human.weighted_minor),
                  margince: money(readings.by_source.margince.weighted_minor),
                })}
              </span>
            </>
          }
        />
      </StatStrip>
      {/* An unpriced deal is a real deal contributing zero money, so the gap
          between eligible and priced is stated beside the total. */}
      {readings.priced_count < readings.eligible_count && (
        <Callout
          tone="warning"
          kind="standing"
          title={t("forecast.partialTitle")}
        >
          {t("forecast.partial", {
            priced: formatAnalyticsNumber(readings.priced_count, locale),
            eligible: formatAnalyticsNumber(readings.eligible_count, locale),
          })}
        </Callout>
      )}
    </>
  );
}

// Whether the landing readings have anything to draw. A managed-teams reading
// has neither landing nor sufficiency, and an old snapshot may hold a range.
export function landsAnything(
  readings: Readings,
  landingUnrecorded = false,
): boolean {
  return Boolean(
    readings.landing ||
      readings.sufficiency ||
      rangeOf(readings.range_low_minor, readings.range_high_minor) ||
      landingUnrecorded,
  );
}

/**
 * Where the period lands: the landing, the modelled range, what the records
 * say and the deal value still needed.
 */
export function ForecastLanding({
  readings,
  locale,
  period,
  landingUnrecorded = false,
  onOpenDeals,
  density,
  title,
}: Readonly<{
  readings: Readings;
  locale: Locale;
  period: ForecastPeriod;
  landingUnrecorded?: boolean;
  onOpenDeals?: () => void;
  density?: "plate";
  // Set where the readings stand as a section of their own, as in a rail.
  title?: string;
}>) {
  const t = useT();
  const currency = readings.base_currency;
  const slot = (minor: number | null | undefined) =>
    formatMoneyOrWord(
      minor,
      currency,
      locale,
      t("format.notForecast"),
      formatAnalyticsMoney,
    );
  const range = rangeOf(readings.range_low_minor, readings.range_high_minor);
  if (!landsAnything(readings, landingUnrecorded)) return null;
  // Every card declares the narrow shape, since the fold is the strip's. A
  // managed-teams reading has neither landing nor sufficiency: summed over
  // separate books, neither would describe any of them. A share's snapshot may
  // predate the landing, so a range alone keeps the strip.
  const strip = (
    <StatStrip density={density}>
      {readings.landing ? (
        <LandingCard
          landing={readings.landing}
          currency={currency}
          locale={locale}
          callMinor={
            readings.landing.measure === "manager_call"
              ? undefined
              : readings.current_call?.amount_minor
          }
        />
      ) : (
        landingUnrecorded && (
          <StatCard
            narrow="row"
            label={t("forecast.landing")}
            value={t("forecast.landingUnrecorded")}
            detail={t("forecast.basis.unknown")}
          />
        )
      )}
      {(readings.landing || range) && (
        <ModelRangeCard
          label={t(`forecast.model.${period}`)}
          range={range}
          wonMinor={readings.won_minor}
          unpriced={readings.eligible_count - readings.priced_count}
          fxMissing={readings.fx_missing_count}
          money={slot}
          onOpen={onOpenDeals}
        />
      )}
      {readings.landing?.system_minor != null && (
        <RecordsLandingCard
          systemMinor={readings.landing.system_minor}
          currency={currency}
          locale={locale}
        />
      )}
      {readings.sufficiency && (
        <SufficiencyCard
          sufficiency={readings.sufficiency}
          currency={currency}
          locale={locale}
        />
      )}
    </StatStrip>
  );
  return title ? (
    <Panel title={title} flatHead>
      {strip}
    </Panel>
  ) : (
    strip
  );
}
