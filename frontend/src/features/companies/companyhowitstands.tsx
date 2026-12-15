import type { components } from "../../api/schema";
import type { useHealthReason } from "../../components/companylookups";
import type {
  HealthRating,
  ReadingTone,
} from "../../design-system/readingtone";
import type { RecordTimeline } from "../../design-system/recordtimeline";
import {
  StandingDims,
  type StandingPeek,
} from "../../design-system/standingdims";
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

/** The account's three ratings as rows, each with what it counts, behind the
 *  Focus card's Breakdown. Every part is read from the CRM's own rows. */
export function CompanyMeasures({
  view,
  dimensions,
  withheld,
}: Readonly<{
  view: Company360;
  dimensions: readonly RatedDimension[];
  // The health section was not shown to this reader.
  withheld: boolean;
}>) {
  const t = useT();
  const words = useStandingWords();
  const peeks: Partial<Record<RatedDimension["key"], StandingPeek>> = {
    relationship: contactsInTouch(view, words),
    commercial: openDeals(view, words),
  };
  return (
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
  );
}

/** The account's time across the foot of its Focus card. */
export function CompanyTimeline({
  view,
  history,
  gapTone,
  onOpenTab,
}: Readonly<{
  view: Company360;
  history: RecordTimeline;
  // The status's tone, when the silence is what the status says.
  gapTone?: ReadingTone;
  onOpenTab?: (tab: CompanyTab) => void;
}>) {
  const words = useStandingWords();
  const { t, locale, zone } = words;
  const { events, gap } = companyTimeline(view, words);
  // The account's line keys its expected close, booked meetings and due steps
  // by these words, so each stop can be named by what it is.
  const nouns: Readonly<Record<string, string>> = {
    close: t("standing.timeline.stop.close"),
    meeting: t("standing.timeline.stop.meeting"),
    step: t("standing.timeline.stop.due"),
  };
  return (
    <StandingTimeline
      label={view.company.display_name}
      asOf={view.as_of}
      record={zone}
      gap={gap && { ...gap, tone: gapTone }}
      events={events.map((event) => ({
        ...event,
        noun: nouns[event.key.split("-")[0] ?? ""],
      }))}
      history={history}
      marks={activityMarks(history.activities, {
        t,
        locale,
        zone,
        record: zone,
        asOf: view.as_of,
        onOpen: onOpenTab && (() => onOpenTab("timeline")),
      })}
    />
  );
}

function useStandingWords() {
  const { locale } = useLocale();
  return {
    t: useT(),
    plural: usePlural(),
    locale,
    zone: useViewerZone(),
    companyZone: useCompanyZone(),
  };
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
