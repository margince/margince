import type { components } from "../../api/schema";
import {
  HEALTH_DIMENSION_LABEL,
  type useHealthReason,
} from "../../components/companylookups";
import type {
  HealthRating,
  ReadingTone,
} from "../../design-system/readingtone";
import type { RecordTimeline } from "../../design-system/recordtimeline";
import {
  StandingDims,
  type StandingPeek,
} from "../../design-system/standingdims";
import { HealthRing } from "../../design-system/standingring";
import { StandingTimeline } from "../../design-system/standingtimeline";
import { formatNumber } from "../../format/format";
import {
  type Locale,
  type PluralTranslator,
  useLocale,
  usePlural,
  useT,
} from "../../i18n";
import type { CompanyTab } from "../../lib/companytab";
import { useCompanyZone } from "../../lib/companyzone";
import { activityMarks } from "../../lib/standingmarks";
import { useViewerZone } from "../../lib/viewerzone";
import { companyDimRows, type RatedDimension } from "./companystanding";
import { companyTimeline } from "./companystanding.events";
import { contactsInTouch, openDeals } from "./companystanding.peeks";

type Company360 = components["schemas"]["Company360"];

/**
 * What sits behind the account's Focus card's Details: the three ratings as a
 * ring with their rows, then the account's time. Every part is read from the
 * CRM's own rows.
 */
export function CompanyStandingDetails({
  view,
  dimensions,
  withheld,
  word,
  tone,
  history,
  onOpenTab,
}: Readonly<{
  view: Company360;
  dimensions: readonly RatedDimension[];
  // The health section was not shown to this reader.
  withheld: boolean;
  // The status word and tone, which the ring's centre repeats.
  word: string;
  tone: ReadingTone;
  history: RecordTimeline;
  onOpenTab?: (tab: CompanyTab) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const words = { t, plural, locale, zone, companyZone };
  const { events, gap } = companyTimeline(view, words);
  const peeks: Partial<Record<RatedDimension["key"], StandingPeek>> = {
    relationship: contactsInTouch(view, words),
    commercial: openDeals(view, words),
  };
  const openHistory = onOpenTab && (() => onOpenTab("timeline"));
  return (
    <>
      <div className="focus-card-readings">
        <HealthRing
          arcs={dimensions.map((dimension) => ({
            key: dimension.key,
            label: t(HEALTH_DIMENSION_LABEL[dimension.key]),
            rating: dimension.rating,
          }))}
          word={word}
          tone={tone}
        />
        <StandingDims
          dims={companyDimRows(dimensions, withheld).map((row) => ({
            key: row.key,
            label: t(row.label),
            value: t(row.value),
            sub: row.sub,
            tone: row.tone,
            peek: peeks[row.key],
          }))}
        />
      </div>
      <StandingTimeline
        label={view.company.display_name}
        asOf={view.as_of}
        record={zone}
        gap={gap}
        events={events}
        history={history}
        marks={activityMarks(history.activities, {
          t,
          locale,
          zone,
          record: zone,
          asOf: view.as_of,
          onOpen: openHistory,
        })}
      />
    </>
  );
}

/** The three dimensions as this page rates them: relationship and commercial
 *  from the 360, payment from the finance summary. */
export function ratedDimensions({
  view,
  payment,
  healthReason,
  plural,
  locale,
}: Readonly<{
  view: Company360;
  payment?: {
    rating: HealthRating;
    reason: string;
    onTime?: { count: number; total: number };
  };
  healthReason: ReturnType<typeof useHealthReason>;
  plural: PluralTranslator;
  locale: Locale;
}>): RatedDimension[] {
  const { relationship, commercial } = view.health ?? {};
  return [
    {
      key: "relationship",
      rating: relationship?.rating,
      reason: relationship && healthReason(relationship),
    },
    {
      key: "commercial",
      rating: commercial?.rating,
      reason: commercial && healthReason(commercial),
    },
    {
      key: "payment",
      rating: payment?.rating,
      // A count of settled invoices says more than the habit sentence. The
      // exception is money overdue now, which is why the rating is at risk.
      reason:
        payment?.onTime && payment.rating !== "at_risk"
          ? plural("co.health.payment.paidOnTime", payment.onTime.total, {
              count: formatNumber(payment.onTime.count, locale),
              total: formatNumber(payment.onTime.total, locale),
            })
          : payment?.reason,
    },
  ];
}
