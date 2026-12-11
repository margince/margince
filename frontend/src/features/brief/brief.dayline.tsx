// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type CSSProperties, useId } from "react";
import { Badge, Button } from "../../design-system/atoms";
import { Eyebrow } from "../../design-system/eyebrow";
import {
  activityPlacedAt,
  activityStartsIn,
  activityTimeOfDay,
} from "../../format/activitywhen";
import {
  formatHourOfDay,
  formatNumber,
  formatTimeOfDay,
} from "../../format/format";
import { useNow } from "../../format/now";
import { zoneOffsetMs } from "../../format/timezone";
import { useLocale, usePlural, useT } from "../../i18n";
import { isUnprepared } from "../../lib/meetingreadiness";
import { useViewerZone } from "../../lib/viewerzone";
import type { Worklist, WorklistItem } from "../../lib/worklisttypes";
import {
  byStart,
  CalendarNotice,
  MEETING,
  MeetingTitle,
  rowsFrom,
  withoutCalendar,
} from "./brief.schedule";

const DAY_MS = 86_400_000;
// The line always spans a working day, and widens for a meeting outside it.
const FIRST_HOUR = 8;
const LAST_HOUR = 18;
// The stretch of the day a meeting's name may take on the line. Names closer
// than this never share a row, and a longer name is cut to fit it.
const NAME_MINUTES = 300;
// A name with less room than this before the line's end opens leftward.
const MIN_NAME_MINUTES = 180;

/** Minutes since local midnight on the reader's clock. */
function minuteOfDay(utcMs: number, zone: string): number {
  const local = utcMs + zoneOffsetMs(utcMs, zone);
  return (((local % DAY_MS) + DAY_MS) % DAY_MS) / 60_000;
}

type Timed = Readonly<{ item: WorklistItem; start: number; minute: number }>;
type Placed = Timed &
  Readonly<{ lane: number; opensLeft: boolean; reach: number }>;

/** Each timed meeting at its start, by start. */
function timedMeetings(day: Worklist, zone: string): Timed[] {
  const timed: Timed[] = [];
  for (const item of byStart(rowsFrom(day, MEETING))) {
    if (item.occurred_precision === "day" || !item.due_at) continue;
    const start = Date.parse(
      activityPlacedAt(
        { at: item.due_at, precision: item.occurred_precision },
        zone,
      ),
    );
    timed.push({ item, start, minute: minuteOfDay(start, zone) });
  }
  return timed;
}

/**
 * Each meeting on the first row its name fits on beside the names already
 * drawn, or on a new row. A name never reaches past either end of the line,
 * so it stays inside the card.
 */
function inRows(
  timed: readonly Timed[],
  roomBefore: (minute: number) => number,
  span: number,
): Placed[] {
  const freeFrom: number[] = [];
  return timed.map((meeting) => {
    const before = roomBefore(meeting.minute);
    const after = span - before;
    const left = after < MIN_NAME_MINUTES && before > after;
    const reach = Math.min(NAME_MINUTES, left ? before : after);
    const from = left ? meeting.minute - reach : meeting.minute;
    const fits = freeFrom.findIndex((free) => free <= from);
    const lane = fits >= 0 ? fits : freeFrom.length;
    freeFrom[lane] = from + reach;
    return { ...meeting, lane, opensLeft: left, reach };
  });
}

/**
 * Whether the line can place every meeting of the day. A meeting known only
 * by its day has no start, so a day holding one keeps the list.
 */
export function allMeetingsTimed(day: Worklist): boolean {
  const meetings = rowsFrom(day, MEETING);
  return (
    meetings.length > 0 &&
    meetings.every(
      (item) => item.occurred_precision !== "day" && Boolean(item.due_at),
    )
  );
}

/**
 * Today's external meetings on one line across the working day, with the
 * current minute marked. It reads the worklist day Home already holds. A
 * meeting opens from its name; the next one offers its brief.
 */
export function DayLine({
  day,
  onOpenMeeting,
  onPrepareMeeting,
  now,
}: Readonly<{
  day: Worklist;
  onOpenMeeting?: (id: string) => void;
  onPrepareMeeting?: (id: string) => void;
  /** The clock the line marks; the live minute when absent. */
  now?: number;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const titleId = useId();
  const liveNow = useNow(now === undefined ? 60_000 : 0);
  const at = now ?? liveNow;
  const timed = timedMeetings(day, zone);
  const earliest = timed[0];
  if (!earliest) return null;
  const nowMinute = minuteOfDay(at, zone);
  // The line always holds now, so a reader early or late still sees where
  // they stand against the day's meetings.
  const first = Math.min(
    FIRST_HOUR,
    Math.floor(earliest.minute / 60),
    Math.floor(nowMinute / 60),
  );
  const last = Math.max(
    LAST_HOUR,
    Math.min(24, Math.ceil(((timed.at(-1)?.minute ?? 0) + 30) / 60)),
    Math.min(24, Math.ceil((nowMinute + 30) / 60)),
  );
  const span = (last - first) * 60;
  const share = (minute: number) =>
    Math.max(0, Math.min(span, minute - first * 60)) / span;
  const x = (minute: number) => `${share(minute) * 100}%`;
  const placed = inRows(timed, (minute) => share(minute) * span, span);
  const ahead = placed.filter(({ start }) => start > at);
  const next = ahead[0]?.item;
  const midnight = at - minuteOfDay(at, zone) * 60_000;
  const hours = [];
  for (let hour = first; hour <= last; hour += 2) hours.push(hour);
  return (
    <section className="hz-day" aria-labelledby={titleId}>
      <div className="hz-day-lab">
        <Eyebrow as="h2" size="xsmall" id={titleId}>
          {t("brief.panel.schedule")}
        </Eyebrow>
        <p className="t-caption">
          {ahead.length > 0
            ? plural("brief.agenda.meetings", ahead.length, {
                count: formatNumber(ahead.length, locale),
              })
            : t("brief.schedule.clearRest")}
        </p>
        {next && (
          <NextMeeting item={next} at={at} onPrepare={onPrepareMeeting} />
        )}
        {withoutCalendar(day) && (
          <p className="t-caption">
            <CalendarNotice
              sentence={t("brief.schedule.notConnected")}
              verb={t("brief.schedule.connect")}
            />
          </p>
        )}
      </div>
      <div className="hz-day-scroll">
        <div
          className="hz-day-track"
          style={
            {
              "--now": x(nowMinute),
              "--rows": Math.max(...placed.map(({ lane }) => lane)) + 1,
              "--hours": last - first,
            } as CSSProperties
          }
        >
          <div className="hz-day-hours t-caption t-num" aria-hidden="true">
            {hours.map((hour) => (
              <span key={hour} style={{ "--x": x(hour * 60) } as CSSProperties}>
                {formatHourOfDay(
                  new Date(midnight + hour * 3_600_000).toISOString(),
                  locale,
                  zone,
                )}
              </span>
            ))}
          </div>
          <span className="hz-day-axis" aria-hidden="true" />
          {nowMinute > first * 60 && nowMinute < last * 60 && (
            <span className="hz-day-now t-num" aria-hidden="true">
              {formatTimeOfDay(new Date(at).toISOString(), locale, zone)}
            </span>
          )}
          <ol className="hz-day-items">
            {placed.map(({ item, start, minute, lane, opensLeft, reach }) => (
              <li
                key={item.id}
                className={
                  start <= at ? "hz-day-meeting is-past" : "hz-day-meeting"
                }
                data-edge={opensLeft ? "end" : undefined}
                style={
                  {
                    "--x": x(minute),
                    "--lane": lane,
                    "--name": `${(reach / span) * 100}%`,
                  } as CSSProperties
                }
              >
                <span className="hz-day-dot" aria-hidden="true" />
                <span className="hz-day-event">
                  <span className="t-caption t-num">
                    {activityTimeOfDay(
                      item.due_at ?? "",
                      item.occurred_precision,
                      locale,
                      zone,
                    )}
                  </span>
                  <MeetingTitle item={item} onOpenMeeting={onOpenMeeting} />
                  {isUnprepared(item) && (
                    <Badge job="status" tone="warning">
                      {t("worklist.needsPrep")}
                    </Badge>
                  )}
                </span>
              </li>
            ))}
          </ol>
        </div>
      </div>
    </section>
  );
}

/** How soon the next meeting starts, and the way into its brief. */
function NextMeeting({
  item,
  at,
  onPrepare,
}: Readonly<{
  item: WorklistItem;
  at: number;
  onPrepare?: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const startsIn = item.due_at
    ? activityStartsIn(
        { at: item.due_at, precision: item.occurred_precision },
        at,
        locale,
      )
    : null;
  return (
    <>
      {startsIn && <p className="t-caption">{startsIn}</p>}
      {onPrepare && (
        <Button
          variant="ai"
          className="hz-day-prep"
          onClick={() => onPrepare(item.id)}
        >
          {t("worklist.verb.open_meeting_brief")}
        </Button>
      )}
    </>
  );
}
