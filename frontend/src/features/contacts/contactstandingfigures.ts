import type { components } from "../../api/schema";
import type {
  TimelineEvent,
  TimelineGap,
} from "../../design-system/standingtimeline";
import {
  type ActivityMoment,
  activityDay,
  activityDaysAway,
  activityPlacedAt,
} from "../../format/activitywhen";
import { formatNumber } from "../../format/format";
import { formatDayMonth } from "../../format/format.dates";
import { daysPast } from "../../format/lateness";
import { type Locale, type Translator, translatePlural } from "../../i18n";
import { omitted } from "../../lib/contact360";
import { recordsAnotherMeeting } from "../../lib/meetingrecord";
import { readerOpens } from "../../lib/standingmarks";
import { contactFirstName } from "./contactfirstname";
import { owedPromises } from "./contactpromises";

type Contact360 = components["schemas"]["Contact360"];
type Activity = components["schemas"]["Activity"];

/** How dates and counts are worded on this read. */
export type StandingWords = Readonly<{
  t: Translator;
  locale: Locale;
  zone: string;
  companyZone?: string;
}>;

const CALLED_OFF = new Set(["canceled", "no_show", "rescheduled"]);

// Done meetings past this many crowd the axis and stretch it back years.
const MEETINGS_DRAWN = 3;

// How many of the record's days have passed since a moment, as of the read.
function daysSince(
  { at, precision }: ActivityMoment,
  view: Contact360,
  words: StandingWords,
): number {
  const asOf = Date.parse(view.as_of);
  return -activityDaysAway(at, precision, asOf, words.zone, words.zone);
}

/** The row behind their last word, by the id the 360 cites for it. */
export function lastInboundRow(view: Contact360): Activity | undefined {
  const id = view.last_inbound_activity_id;
  return id
    ? view.activities?.data.find((row) => row.id === id && readerOpens(row))
    : undefined;
}

/** When they last wrote, read the way the wire says it is known. */
export function lastInbound(view: Contact360): ActivityMoment | undefined {
  const at = view.last_inbound_at;
  return at
    ? { at, precision: view.last_inbound_precision ?? "instant" }
    : undefined;
}

/** "39 days ago", or today, counted against the read. */
export function daysAgo(
  moment: ActivityMoment,
  view: Contact360,
  words: StandingWords,
) {
  const days = daysSince(moment, view, words);
  if (days < 1) {
    return words.t("contact.strip.today");
  }
  return translatePlural(words.locale, "contact.standing.daysAgo", days, {
    count: formatNumber(days, words.locale),
  });
}

/** What the timeline draws: the meetings held, our promises with a date, the
 *  newest message from them, and the meeting booked ahead. */
export function contactTimelineEvents(
  view: Contact360,
  words: StandingWords,
): TimelineEvent[] {
  return [
    ...heldMeetings(view, words),
    ...datedPromises(view, words),
    ...lastWrote(view, words),
    ...meetingAhead(view, words),
  ];
}

function heldMeetings(view: Contact360, words: StandingWords): TimelineEvent[] {
  const { t, locale, zone } = words;
  const asOf = Date.parse(view.as_of);
  return (view.activities?.data ?? [])
    .filter(
      (row) =>
        row.kind === "meeting" &&
        readerOpens(row) &&
        !CALLED_OFF.has(row.meeting_status ?? "") &&
        !recordsAnotherMeeting(row) &&
        Date.parse(row.occurred_at ?? "") <= asOf,
    )
    .sort((a, b) => Date.parse(b.occurred_at) - Date.parse(a.occurred_at))
    .slice(0, MEETINGS_DRAWN)
    .map((row) => ({
      key: `meeting-${row.id}`,
      at: activityPlacedAt(
        { at: row.occurred_at, precision: row.occurred_precision },
        zone,
      ),
      precision: "instant",
      title: row.subject ?? t("contact.standing.event.meeting"),
      sub: `${activityDay(row.occurred_at, row.occurred_precision, locale, zone, formatDayMonth)} · ${t("contact.standing.event.meetingKind")}`,
      kind: "done",
      activityIds: [row.id],
    }));
}

function datedPromises(
  view: Contact360,
  words: StandingWords,
): TimelineEvent[] {
  const { t, locale, zone } = words;
  const asOf = Date.parse(view.as_of);
  return (owedPromises(view, t, words) ?? []).flatMap(
    ({ key, title, due, zone: dueZone }): TimelineEvent[] => {
      if (!due) {
        return [];
      }
      const late = daysPast(Date.parse(due), asOf).late;
      const day = formatDayMonth(due, locale, dueZone ?? zone);
      return [
        {
          key: `promise-${key}`,
          at: due,
          precision: "instant",
          // The card names what was promised; the line names it by its kind.
          title,
          noun: t("contact.standing.event.promiseDue"),
          sub: t("co.next.due", { when: day }),
          kind: late ? "late" : "ahead",
        },
      ];
    },
  );
}

function lastWrote(view: Contact360, words: StandingWords): TimelineEvent[] {
  const { t, locale, zone } = words;
  const inbound = lastInbound(view);
  if (!inbound || omitted(view, "last_touch")) {
    return [];
  }
  const { at, precision } = inbound;
  const row = lastInboundRow(view);
  return [
    {
      key: "last-inbound",
      at: activityPlacedAt(inbound, zone),
      precision: "instant",
      title: t("standing.wrote", {
        name: contactFirstName(view.contact),
      }),
      sub: activityDay(at, precision, locale, zone, formatDayMonth),
      kind: "last",
      activityIds: row ? [row.id] : undefined,
    },
  ];
}

function meetingAhead(view: Contact360, words: StandingWords): TimelineEvent[] {
  const { t, locale, zone } = words;
  const meeting = view.next_meeting;
  if (!meeting) {
    return [];
  }
  return [
    {
      key: `ahead-${meeting.activity_id}`,
      at: activityPlacedAt(
        { at: meeting.starts_at, precision: meeting.occurred_precision },
        zone,
      ),
      precision: "instant",
      title: meeting.subject ?? t("contact.standing.event.meeting"),
      sub: activityDay(
        meeting.starts_at,
        meeting.occurred_precision,
        locale,
        zone,
        formatDayMonth,
      ),
      kind: "ahead",
    },
  ];
}

/** Recorded contact exchange age, including calls and meetings. */
export function contactGap(
  view: Contact360,
  words: StandingWords,
): TimelineGap | undefined {
  if (omitted(view, "last_touch")) {
    return undefined;
  }
  const from = view.last_contact_at ?? undefined;
  if (!from) {
    return undefined;
  }
  const precision = view.last_contact_precision ?? "instant";
  const days = daysSince({ at: from, precision }, view, words);
  if (days < 1) {
    return undefined;
  }
  const { t, locale } = words;
  return {
    from,
    title: translatePlural(locale, "standing.days", days, {
      count: formatNumber(days, locale),
    }),
    sub: t("contact.standing.lastRecordedExchange"),
  };
}
