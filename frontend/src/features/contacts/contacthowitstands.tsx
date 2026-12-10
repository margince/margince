import type { components } from "../../api/schema";
import { bandTone, type ReadingTone } from "../../design-system/readingtone";
import type { RecordTimeline } from "../../design-system/recordtimeline";
import {
  type StandingDim,
  StandingDims,
} from "../../design-system/standingdims";
import { StandingTimeline } from "../../design-system/standingtimeline";
import {
  type Locale,
  type Translator,
  useLocale,
  usePlural,
  useT,
} from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import type { ContactTab } from "../../lib/contacttab";
import { activityMarks } from "../../lib/standingmarks";
import { useViewerZone } from "../../lib/viewerzone";
import { type ContactVerdict, contactDims } from "./contactstanding";
import { type ContactPeeks, contactPeeks } from "./contactstanding.peeks";
import {
  contactGap,
  contactTimelineEvents,
  type StandingWords,
} from "./contactstandingfigures";
import { strengthSentence } from "./contactstrengthsentence";
import { changeSentence } from "./relationshipchange";

type Contact360 = components["schemas"]["Contact360"];

/**
 * What the contact's status rests on, behind the Focus card's Breakdown: the
 * strength band, then the three readings, each with what it counts. Every
 * number is the server's or counted from rows on this read; nothing is a
 * model's.
 */
export function ContactMeasures({
  view,
  verdict,
  onOpenTab,
}: Readonly<{
  view: Contact360;
  verdict: ContactVerdict | null;
  // The page's own tab move, which keeps the reader's way back.
  onOpenTab: (tab: ContactTab) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const peeks = contactPeeks(
    view,
    { t, plural, locale, zone, companyZone },
    () => onOpenTab("timeline"),
  );
  const strength = strengthDim(view, verdict, t, locale, zone);
  const dims = contactDims(view, t, locale, { zone, companyZone }).map(
    (dim) => ({ ...dim, peek: peeks[dim.key as keyof ContactPeeks] }),
  );
  return (
    <StandingDims
      label={t("contact.standing.dims")}
      dims={strength ? [strength, ...dims] : dims}
    />
  );
}

// The band in words, never the bare score, which asks what it is out of. Its
// line is the change the verdict was read under, unless the verdict already
// says it, else what the band is made of.
function strengthDim(
  view: Contact360,
  verdict: ContactVerdict | null,
  t: Translator,
  locale: Locale,
  zone: string,
): StandingDim | undefined {
  const strength = view.strength;
  if (!strength) {
    return undefined;
  }
  const change = verdict?.change
    ? changeSentence(verdict.change, t)
    : undefined;
  return {
    key: "strength",
    label: t("contact.standing.dim.strength"),
    value:
      strength.bucket === "none"
        ? t("contact.standing.none")
        : t(`contact.bandBadge.${strength.bucket}`),
    sub:
      change && change !== verdict?.sentence
        ? change
        : strengthSentence(strength, t, locale, zone),
    tone: bandTone(strength.bucket),
  };
}

/** The contact's time across the foot of its Focus card. */
export function ContactTimeline({
  view,
  history,
  gapTone,
  onOpenTab,
}: Readonly<{
  view: Contact360;
  // The card's own timeline read, which the axis pages on a wider zoom.
  history: RecordTimeline;
  // The status's tone, when the silence is what the status says.
  gapTone?: ReadingTone;
  onOpenTab: (tab: ContactTab) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const words: StandingWords = { t, locale, zone, companyZone };
  const gap = contactGap(view, words);
  return (
    <StandingTimeline
      label={t("standing.timeline.label", {
        name: view.contact.full_name,
      })}
      asOf={view.as_of}
      record={zone}
      gap={gap && { ...gap, tone: gapTone }}
      events={contactTimelineEvents(view, words)}
      history={history}
      marks={activityMarks(history.activities, {
        t,
        locale,
        zone,
        record: zone,
        asOf: view.as_of,
        onOpen: () => onOpenTab("timeline"),
      })}
    />
  );
}
