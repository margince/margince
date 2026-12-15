// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import type { TimelineMark } from "../design-system/standingtimeline";
import { ACTIVITY_KIND_LABEL } from "../design-system/timelineentry";
import {
  activityDay,
  activityHasHappened,
  activityIsAhead,
  activityPlacedAt,
} from "../format/activitywhen";
import { formatDayMonth } from "../format/format.dates";
import type { Locale, Translator } from "../i18n";
import { labelFor } from "./labelfor";
import { authorName, correspondenceSide } from "./messagevoice";

type Activity = components["schemas"]["Activity"];

// A meeting that never took place, or has not yet, is no logged item.
export const NOT_HELD = new Set([
  "booked",
  "canceled",
  "no_show",
  "rescheduled",
]);

/** Whether this reader may open the row. A record's standing counts only these:
 *  a row withheld from them exists, yet moves no mark, stop, tile or silence. */
export function readerOpens(row: Pick<Activity, "content_state">): boolean {
  return row.content_state !== "withheld";
}

/** A meeting is booked when its status is missing, null or `booked`: a calendar
 *  meeting arrives with none, and the server counts it the same way. */
export function isBookedMeeting(
  row: Pick<Activity, "meeting_status">,
): boolean {
  return row.meeting_status == null || row.meeting_status === "booked";
}

/**
 * The soonest meeting booked ahead of `asOf`, if the page holds one. `record`
 * is the installation zone, as the server reads a next meeting. It says which
 * date is today for a date-only meeting and where that date begins.
 */
export function nextBookedMeeting(
  activities: readonly Activity[],
  asOf: string,
  record: string,
): Activity | undefined {
  const now = Date.parse(asOf);
  const start = (row: Activity): number =>
    Date.parse(
      activityPlacedAt(
        { at: row.occurred_at, precision: row.occurred_precision },
        record,
      ),
    );
  return activities
    .filter(
      (row) =>
        row.kind === "meeting" &&
        isBookedMeeting(row) &&
        !row.archived_at &&
        readerOpens(row) &&
        activityIsAhead(row.occurred_at, row.occurred_precision, now, record),
    )
    .sort((a, b) => start(a) - start(b) || (a.id < b.id ? -1 : 1))[0];
}

/**
 * The logged items and messages a record's page already loaded, as the marks
 * its timeline draws: mail, calls, meetings held and notes. A task is a promise
 * rather than a thing that happened, so it stays a dot with a label. A row this
 * reader may not open is left out, and a name shows only where the row has one.
 */
export function activityMarks(
  rows: readonly Activity[],
  words: Readonly<{
    t: Translator;
    locale: Locale;
    zone: string;
    // The record zone, which a date-only activity is read in.
    record: string;
    // The instant the record was read at; nothing after it has happened.
    asOf: string;
    // Where pressing a card row goes, when the page has a History tab to open.
    onOpen?: () => void;
  }>,
): TimelineMark[] {
  const { t, locale, zone, record, onOpen } = words;
  const asOf = Date.parse(words.asOf);
  return rows
    .filter(
      (row) =>
        row.kind !== "task" &&
        !row.archived_at &&
        readerOpens(row) &&
        !NOT_HELD.has(row.meeting_status ?? "") &&
        activityHasHappened(row, asOf, record),
    )
    .map((row): TimelineMark => {
      const what = t(labelFor(ACTIVITY_KIND_LABEL, row.kind));
      return {
        key: row.id,
        at: row.occurred_at,
        precision: row.occurred_precision,
        kind: row.kind,
        side: sideOf(row),
        what,
        title: (row.subject ?? row.email_summary?.subject)?.trim() || what,
        detail: messageDetail(row, t),
        when: activityDay(
          row.occurred_at,
          row.occurred_precision,
          locale,
          zone,
          formatDayMonth,
        ),
        onOpen,
      };
    });
}

// sideOf is which side wrote the row: known authorship first, then the
// transport direction the summary or the row records. A meeting or a note
// went neither way, whatever direction it was filed with.
function sideOf(row: Activity): "ours" | "theirs" | undefined {
  if (row.kind === "meeting" || row.kind === "note") {
    return undefined;
  }
  return correspondenceSide({
    ...row,
    direction: row.email_summary?.direction ?? row.direction,
  });
}

/**
 * Who wrote a message, and with whom when the row says ("From Dana Reyes",
 * "Sent"). Calls and meetings carry no named far side on a list row, so they
 * carry no detail.
 */
export function messageDetail(
  row: Activity,
  t: Translator,
): string | undefined {
  if (row.kind !== "email" && row.kind !== "message") {
    return undefined;
  }
  const side = sideOf(row);
  const who = row.email_summary?.counterparty;
  if (side === "ours") {
    return who ? t("timeline.sentTo", { who }) : t("timeline.sent");
  }
  if (side === "theirs") {
    // The sender is the recorded author when the row names no counterparty.
    const from = who ?? authorName(row);
    return from
      ? t("timeline.receivedFrom", { who: from })
      : t("timeline.received");
  }
  return who ?? undefined;
}
