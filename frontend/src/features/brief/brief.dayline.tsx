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
import { formatNumber, formatTimeOfDay } from "../../format/format";
import { useNow } from "../../format/now";
import { zoneOffsetMs } from "../../format/timezone";
import { useLocale, usePlural, useT } from "../../i18n";
import { isUnprepared } from "../../lib/meetingreadiness";
import { useViewerZone } from "../../lib/viewerzone";
import type { Worklist, WorklistItem } from "../../lib/worklisttypes";
import { byStart, MEETING, MeetingTitle, rowsFrom } from "./brief.schedule";

const DAY_MS = 86_400_000;
// The line always spans a working day, and widens for a meeting outside it.
const FIRST_HOUR = 8;
const LAST_HOUR = 18;
// Two meetings closer than this share no row, or their names would overlap.
const CROWDED_MINUTES = 100;
// Past this share of the line a pill opens leftward, so it stays inside the card.
const END_SHARE = 0.7;

/** Minutes since local midnight on the reader's clock. */
function minuteOfDay(utcMs: number, zone: string): number {
  const local = utcMs + zoneOffsetMs(utcMs, zone);
  return (((local % DAY_MS) + DAY_MS) % DAY_MS) / 60_000;
}

type Placed = Readonly<{
  item: WorklistItem;
  start: number;
  minute: number;
  lane: number;
}>;

/** Each timed meeting at its start, on the upper row unless the one before crowds it. */
function placeMeetings(day: Worklist, zone: string): Placed[] {
  const placed: Placed[] = [];
  for (const item of byStart(rowsFrom(day, MEETING))) {
    if (item.occurred_precision === "day" || !item.due_at) continue;
    const start = Date.parse(
      activityPlacedAt(
        { at: item.due_at, precision: item.occurred_precision },
        zone,
      ),
    );
    const minute = minuteOfDay(start, zone);
    const before = placed.at(-1);
    const crowded = before && minute - before.minute < CROWDED_MINUTES;
    placed.push({ item, start, minute, lane: crowded ? 1 - before.lane : 0 });
  }
  return placed;
}

/** Whether the day holds a meeting with a start the line can place. */
export function hasTimedMeetings(day: Worklist): boolean {
  return rowsFrom(day, MEETING).some(
    (item) => item.occurred_precision !== "day" && Boolean(item.due_at),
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
  const placed = placeMeetings(day, zone);
  const earliest = placed[0];
  if (!earliest) return null;
  const first = Math.min(FIRST_HOUR, Math.floor(earliest.minute / 60));
  const last = Math.max(
    LAST_HOUR,
    Math.min(24, Math.ceil(((placed.at(-1)?.minute ?? 0) + 30) / 60)),
  );
  const span = (last - first) * 60;
  const share = (minute: number) =>
    Math.max(0, Math.min(span, minute - first * 60)) / span;
  const x = (minute: number) => `${share(minute) * 100}%`;
  const nowMinute = minuteOfDay(at, zone);
  const ahead = placed.filter(({ start }) => start > at);
  const next = ahead[0]?.item;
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
      </div>
      <div className="hz-day-scroll">
        <div
          className="hz-day-track"
          style={{ "--now": x(nowMinute) } as CSSProperties}
        >
          <div className="hz-day-hours t-caption t-num" aria-hidden="true">
            {hours.map((hour) => (
              <span key={hour} style={{ "--x": x(hour * 60) } as CSSProperties}>
                {String(hour).padStart(2, "0")}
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
            {placed.map(({ item, start, minute, lane }) => (
              <li
                key={item.id}
                className={
                  start <= at ? "hz-day-meeting is-past" : "hz-day-meeting"
                }
                data-lane={lane}
                data-edge={share(minute) > END_SHARE ? "end" : undefined}
                style={{ "--x": x(minute) } as CSSProperties}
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
