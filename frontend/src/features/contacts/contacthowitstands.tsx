import type { components } from "../../api/schema";
import type { RecordTimeline } from "../../design-system/recordtimeline";
import { StandingDims } from "../../design-system/standingdims";
import { StrengthRing } from "../../design-system/standingring";
import { StandingTimeline } from "../../design-system/standingtimeline";
import { activityDay } from "../../format/activitywhen";
import { formatDayMonth } from "../../format/format.dates";
import { useLocale, usePlural, useT } from "../../i18n";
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
type RelationshipChange = components["schemas"]["ContactRelationshipChange"];

/**
 * What sits behind the contact's Focus card's Details: the strength ring with
 * the three readings beside it, then the dated timeline. Every number is the
 * server's or counted from rows on this read; nothing is a model's.
 */
export function ContactStandingDetails({
  view,
  verdict,
  history,
  onOpenTab,
}: Readonly<{
  view: Contact360;
  verdict: ContactVerdict | null;
  // The card's own timeline read, which the axis pages on a wider zoom.
  history: RecordTimeline;
  // The page's own tab move, which keeps the reader's way back.
  onOpenTab: (tab: ContactTab) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const words: StandingWords = { t, locale, zone, companyZone };
  const openHistory = () => onOpenTab("timeline");
  const peeks = contactPeeks(
    view,
    { t, plural, locale, zone, companyZone },
    openHistory,
  );
  const dims = contactDims(view, t, locale, { zone, companyZone });
  return (
    <>
      <div className="focus-card-readings">
        <StrengthHero
          view={view}
          sentence={verdict?.sentence}
          change={verdict?.change}
        />
        {dims.length > 0 && (
          <StandingDims
            label={t("contact.standing.dims")}
            dims={dims.map((dim) => ({
              ...dim,
              peek: peeks[dim.key as keyof ContactPeeks],
            }))}
          />
        )}
      </div>
      <StandingTimeline
        label={t("standing.timeline.label", {
          name: view.contact.full_name,
        })}
        asOf={view.as_of}
        record={zone}
        gap={contactGap(view, words)}
        events={contactTimelineEvents(view, words)}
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

// The caption is the change the verdict's sentence was read under, unless the
// sentence already says it. It is taken from the verdict, never picked again,
// so the two can never point opposite ways.
function StrengthHero({
  view,
  sentence,
  change,
}: Readonly<{
  view: Contact360;
  sentence?: string;
  change?: RelationshipChange;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const strength = view.strength;
  if (!strength) {
    return null;
  }
  const caption = change ? changeSentence(change, t) : undefined;
  return (
    <div className="pe-standing-hero">
      <StrengthRing
        score={strength.score}
        band={strength.bucket}
        bandLabel={t(`contact.band.${strength.bucket}`)}
        // The server's last-contact clock, which the card's signals read
        // too; the ring's own fold also counts a message no sender is on.
        detail={
          view.last_contact_at
            ? t("contact.strength.detail", {
                last: activityDay(
                  view.last_contact_at,
                  view.last_contact_precision ?? "instant",
                  locale,
                  zone,
                  formatDayMonth,
                ),
              })
            : ""
        }
        explain={strengthSentence(strength, t, locale, zone)}
      />
      {caption && caption !== sentence && (
        <p className="pe-standing-caption t-caption">{caption}</p>
      )}
    </div>
  );
}
