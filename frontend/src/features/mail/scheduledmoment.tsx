// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A new moment for a message already scheduled or held: a day and a time in
// the message's own zone. Rescheduling and Send anyway at a later time both
// pick through here, so the two cannot read one choice in two zones.

import { useState } from "react";
import { DateInput, type ISODate } from "../../design-system/dateinput";
import { type ClockTime, TimeInput } from "../../design-system/timeinput";
import { formatDateTime, isRenderableZone } from "../../format/format";
import { zoneNameAndOffset } from "../../format/timezone";
import { useLocale, useT } from "../../i18n";
import { type ScheduleFields, scheduleFields } from "./composeschedule";
import type { ScheduledSend } from "./scheduledqueue";

/**
 * The zone a message's new moment is read in: the one it was set in, else the
 * reader's. A zone the formatter refuses (a fixed offset) is not one this page
 * can name, so it also falls back to the reader's.
 */
export function messageZone(
  send: Pick<ScheduledSend, "scheduled_intent" | "scheduled_tz">,
  readerZone: string,
): string {
  const zone = send.scheduled_intent?.timezone ?? send.scheduled_tz;
  return zone && isRenderableZone(zone) ? zone : readerZone;
}

/**
 * The zone a message was scheduled in, when it is not the reader's own. Every
 * moment on screen is shown in the reader's zone; this one is named beside it.
 */
export function otherZone(
  send: Pick<ScheduledSend, "scheduled_intent" | "scheduled_tz">,
  readerZone: string,
): string | undefined {
  const zone = messageZone(send, readerZone);
  return zone === readerZone ? undefined : zone;
}

/**
 * The moment in the zone it was scheduled in, beside the reader's time. It
 * keeps the date, because that zone's calendar can be a day off the reader's.
 */
export function ZoneAside({
  send,
  readerZone,
}: Readonly<{ send: ScheduledSend; readerZone: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = otherZone(send, readerZone);
  if (!zone) return null;
  return (
    <span className="t-caption">
      {" "}
      {t("sched.alsoInZone", {
        time: formatDateTime(send.scheduled_at, locale, zone),
        zone: zoneNameAndOffset(locale, new Date(send.scheduled_at), zone),
      })}
    </span>
  );
}

/** The day and time being picked, and the moment they make in `zone`. */
export function useMomentChoice(zone: string, now: Date) {
  const [day, setDay] = useState<ISODate | "">("");
  const [time, setTime] = useState<ClockTime | "">("");
  const fields: ScheduleFields =
    day && time ? scheduleFields(`${day}T${time}`, undefined, zone) : {};
  const past =
    fields.scheduled_at !== undefined &&
    new Date(fields.scheduled_at).getTime() <= now.getTime();
  return {
    day,
    setDay,
    time,
    setTime,
    fields,
    /** A whole moment is picked and it is in the past. */
    past,
    /** A whole moment is picked and it is still ahead. */
    ready: fields.scheduled_at !== undefined && !past,
  };
}

export type MomentChoice = ReturnType<typeof useMomentChoice>;

export function MomentFields({
  choice,
  dayLabel,
  timeLabel,
}: Readonly<{ choice: MomentChoice; dayLabel: string; timeLabel: string }>) {
  return (
    <>
      <DateInput
        aria-label={dayLabel}
        value={choice.day}
        onChange={(event) => choice.setDay(event.target.value)}
      />
      <TimeInput
        aria-label={timeLabel}
        value={choice.time}
        onChange={(event) => choice.setTime(event.target.value)}
      />
    </>
  );
}
