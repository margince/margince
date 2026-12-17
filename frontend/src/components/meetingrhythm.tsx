// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { Panel, PanelBody } from "../design-system/panel";
import {
  StandingTimeline,
  type TimelineEvent,
  type TimelineGap,
  type TimelineMark,
} from "../design-system/standingtimeline";
import { zoomStart } from "../design-system/standingtimeline.zoom";
import {
  activityCalendarDays,
  activityDayNearYear,
  activityIsAhead,
  activityPlacedAt,
} from "../format/activitywhen";
import { type Locale, useLocale, useT } from "../i18n";
import { recordsAnotherMeeting } from "../lib/meetingrecord";
import { isBookedMeeting, readerOpens } from "../lib/standingmarks";
import { useViewerZone } from "../lib/viewerzone";
import { calledOff, meetingTitle } from "./meetingrows";

type Activity = components["schemas"]["Activity"];

/** The booked meeting the record reads as next, which may sit on a page of
 *  the list not read yet. */
export type RhythmNextMeeting = Pick<
  components["schemas"]["Contact360NextMeeting"],
  "activity_id" | "starts_at" | "occurred_precision" | "subject"
>;

/** The spine's words, already in the reader's language. */
export type MeetingRhythmLabels = Readonly<{
  // The pane's title ("Meeting rhythm").
  title: string;
  // What the axis is a history of, for a screen reader ("Meetings with Alice").
  label: string;
  // The key's name for the marks ("Meetings").
  meetings: string;
  // A meeting with no subject, and its card's head ("Meeting").
  meeting: string;
  noShow: string;
  canceled: string;
  // A past meeting whose outcome nobody recorded ("Outcome missing").
  awaiting: string;
  // `more` marks a count that pages not read yet may still raise ("17+").
  held: (count: number, more?: boolean) => string;
  noShows: (count: number, more?: boolean) => string;
  // The key's entry for a booked meeting's hollow ring ("Booked").
  booked: string;
  silence: (days: number) => string;
}>;

/** Fewer meetings than this make no rhythm, so the spine is left off. */
export const RHYTHM_MIN_MEETINGS = 3;
// A shorter silence is an ordinary interval between meetings, not a finding.
const QUIET_DAYS = 30;

type RhythmRead = Readonly<{
  asOf: string;
  // The zone a date-only meeting's day is read in.
  record: string;
  next?: RhythmNextMeeting;
  // The oldest instant the list is read back to: older meetings may sit on a
  // page not read yet. Absent once every page is read.
  readBackTo?: number;
}>;

// A booked meeting that nobody called off.
function standsBooked(row: Activity): boolean {
  return isBookedMeeting(row) && !calledOff(row);
}

/** The meetings the spine draws, past whatever their outcome and booked ahead.
 *  A moved meeting, another meeting's transcript and a withheld row are not. */
export function rhythmMeetings(
  rows: readonly Activity[],
  { asOf, record, next }: RhythmRead,
): Readonly<{ past: Activity[]; ahead: TimelineEvent[] }> {
  const now = Date.parse(asOf);
  const drawn = rows.filter(
    (row) =>
      row.kind === "meeting" &&
      // A start that does not parse has no place on the line; one such row
      // must not blank the rest.
      Number.isFinite(Date.parse(row.occurred_at)) &&
      readerOpens(row) &&
      !row.archived_at &&
      !recordsAnotherMeeting(row) &&
      row.meeting_status !== "rescheduled",
  );
  const isAhead = (row: Activity) =>
    activityIsAhead(row.occurred_at, row.occurred_precision, now, record);
  const ahead: TimelineEvent[] = drawn
    .filter((row) => isAhead(row) && standsBooked(row))
    .map((row) => ({
      key: `ahead-${row.id}`,
      at: row.occurred_at,
      precision: row.occurred_precision,
      title: meetingTitle(row.subject) ?? "",
      kind: "ahead",
    }));
  if (next && !drawn.some((row) => row.id === next.activity_id)) {
    ahead.push({
      key: `ahead-${next.activity_id}`,
      at: next.starts_at,
      precision: next.occurred_precision,
      title: meetingTitle(next.subject) ?? "",
      kind: "ahead",
    });
  }
  // A meeting called off keeps its date but is never ahead.
  return {
    past: drawn.filter((row) => !isAhead(row) || calledOff(row)),
    ahead,
  };
}

/** Whether the record has meetings enough for the spine to show a rhythm. */
export function showsMeetingRhythm(
  rows: readonly Activity[],
  read: RhythmRead,
): boolean {
  const { past, ahead } = rhythmMeetings(rows, read);
  return past.length + ahead.length >= RHYTHM_MIN_MEETINGS;
}

/** Meetings held and no-shows in the twelve months before `asOf`. A meeting
 *  the team called off is neither: "missed" would blame the contact. One whose
 *  outcome nobody recorded is in neither count. `partial` says the list is not
 *  read back to the start of those months, so a page unread may add to both. */
export function rhythmCounts(
  past: readonly Activity[],
  { asOf, record, readBackTo = -Infinity }: RhythmRead,
): Readonly<{ held: number; noShows: number; partial: boolean }> {
  const from = zoomStart("year", Date.parse(asOf), []);
  const inYear = past.filter((row) => placed(row, record) >= from);
  const count = (statuses: readonly string[]) =>
    inYear.filter((row) => statuses.includes(row.meeting_status ?? "")).length;
  return {
    held: count(["held"]),
    noShows: count(["no_show"]),
    partial: readBackTo >= from,
  };
}

/** The longest stretch of `QUIET_DAYS` or more with no meeting that took place.
 *  A missed one does not end it; one with no outcome logged likely took place. */
export function longestSilence(
  past: readonly Activity[],
  { asOf, record }: RhythmRead,
): Readonly<{ from: string; to?: string; days: number }> | undefined {
  const met = past
    .filter((row) => row.meeting_status === "held" || standsBooked(row))
    .sort((a, b) => placed(a, record) - placed(b, record));
  let longest: { from: string; to?: string; days: number } | undefined;
  met.forEach((row, index) => {
    const after = met[index + 1];
    const end = after ? placed(after, record) : Date.parse(asOf);
    const days = activityCalendarDays(
      { at: row.occurred_at, precision: row.occurred_precision },
      end,
      record,
    );
    if (days >= QUIET_DAYS && days >= (longest?.days ?? 0)) {
      longest = {
        from: placedAt(row, record),
        to: after && placedAt(after, record),
        days,
      };
    }
  });
  return longest;
}

/** A record's meetings on one `StandingTimeline`, counted in its pane's head.
 *  Withheld, or under `RHYTHM_MIN_MEETINGS` meetings, it draws nothing. */
export function MeetingRhythm({
  meetings,
  next,
  asOf,
  labels,
  readBackTo,
  withheld = false,
}: Readonly<{
  meetings: readonly Activity[];
  next?: RhythmNextMeeting;
  // The instant the record was read at: where today stands. Never the clock.
  asOf: string;
  labels: MeetingRhythmLabels;
  // Where the list stops reading back; see `RhythmRead`. A count that older
  // pages may still raise shows a "+".
  readBackTo?: number;
  withheld?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const read: RhythmRead = { asOf, record: zone, next, readBackTo };
  if (withheld || !showsMeetingRhythm(meetings, read)) return null;
  const { past, ahead } = rhythmMeetings(meetings, read);
  const words: RhythmWords = { labels, locale, zone, now: new Date(asOf) };
  const counts = rhythmCounts(past, read);
  const silence = longestSilence(past, read);
  const gap: TimelineGap | undefined = silence && {
    from: silence.from,
    to: silence.to,
    title: labels.silence(silence.days),
    sub:
      silence.to &&
      t("standing.mark.range", {
        from: dayOf(silence.from, "instant", words),
        to: dayOf(silence.to, "instant", words),
      }),
  };
  return (
    <Panel
      title={labels.title}
      titleAction={
        <span className="t-caption t-num">
          {[
            // "0+" claims nothing the head can use, so an unread year is silent.
            (!counts.partial || counts.held > 0) &&
              labels.held(counts.held, counts.partial),
            counts.noShows > 0 &&
              labels.noShows(counts.noShows, counts.partial),
          ]
            .filter(Boolean)
            .join(" · ")}
        </span>
      }
    >
      <PanelBody>
        <StandingTimeline
          label={labels.label}
          asOf={asOf}
          record={zone}
          axisName={labels.meetings}
          bookedName={labels.booked}
          countMarkers
          narrowZoom="quarter"
          gap={gap}
          marks={past.map((row) => meetingMark(row, words))}
          events={[
            ...past.map((row) => pastEvent(row, words)),
            ...ahead.map((event) => aheadEvent(event, words)),
          ]}
        />
      </PanelBody>
    </Panel>
  );
}

type RhythmWords = Readonly<{
  labels: MeetingRhythmLabels;
  locale: Locale;
  zone: string;
  now: Date;
}>;

function placedAt(row: Activity, record: string): string {
  return activityPlacedAt(
    { at: row.occurred_at, precision: row.occurred_precision },
    record,
  );
}

function placed(row: Activity, record: string): number {
  return Date.parse(placedAt(row, record));
}

function dayOf(
  at: string,
  precision: Activity["occurred_precision"],
  { locale, zone, now }: RhythmWords,
): string {
  return activityDayNearYear(at, precision, locale, zone, now);
}

function stateOf(
  row: Activity,
  { labels }: RhythmWords,
): TimelineMark["state"] {
  if (row.meeting_status === "no_show") {
    return { word: labels.noShow, tone: "warning" };
  }
  if (row.meeting_status === "canceled" || calledOff(row)) {
    return { word: labels.canceled, tone: "muted" };
  }
  return isBookedMeeting(row) ? { word: labels.awaiting } : undefined;
}

function meetingMark(row: Activity, words: RhythmWords): TimelineMark {
  const { meeting } = words.labels;
  return {
    key: row.id,
    at: row.occurred_at,
    precision: row.occurred_precision,
    kind: "meeting",
    what: meeting,
    title: meetingTitle(row.subject) ?? meeting,
    when: dayOf(row.occurred_at, row.occurred_precision, words),
    state: stateOf(row, words),
  };
}

// Its chip stands for it on the line. As an event it holds the default zoom
// open on every meeting, and a missed one is named by how it went.
function pastEvent(row: Activity, words: RhythmWords): TimelineEvent {
  const state = stateOf(row, words);
  const title = meetingTitle(row.subject) ?? words.labels.meeting;
  return {
    key: `meeting-${row.id}`,
    at: row.occurred_at,
    precision: row.occurred_precision,
    title: state?.tone ? state.word : title,
    sub: dayOf(row.occurred_at, row.occurred_precision, words),
    kind: "done",
    activityIds: [row.id],
    noun: words.labels.meeting,
  };
}

function aheadEvent(event: TimelineEvent, words: RhythmWords): TimelineEvent {
  return {
    ...event,
    title: event.title || words.labels.meeting,
    sub: dayOf(event.at, event.precision, words),
  };
}
