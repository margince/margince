// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type CSSProperties, useId, useState } from "react";
import { Badge, Button } from "../../design-system/atoms";
import { Eyebrow } from "../../design-system/eyebrow";
import { useTooltip } from "../../design-system/tooltip";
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
import { type Locale, useLocale, usePlural, useT } from "../../i18n";
import { isUnprepared } from "../../lib/meetingreadiness";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import type { Worklist, WorklistItem } from "../../lib/worklisttypes";
import { FACES, type Face, placePills, usePillWidths } from "./brief.daylayout";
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

/** Where the reader's day starts, on their own wall clock. */
function dayStartOf(utcMs: number, zone: string): number {
  const local = utcMs + zoneOffsetMs(utcMs, zone);
  return local - (((local % DAY_MS) + DAY_MS) % DAY_MS);
}

/**
 * Wall-clock minutes from the reader's day start. A meeting past their midnight
 * counts on past 24 hours, so it never wraps to the line's start.
 */
function minuteOf(utcMs: number, zone: string, dayStart: number): number {
  return (utcMs + zoneOffsetMs(utcMs, zone) - dayStart) / 60_000;
}

/** An hour on the wall clock, which is where pills sit on a daylight-saving day. */
function hourLabel(hour: number, locale: Locale): string {
  const wall = Date.UTC(2000, 0, 1, ((hour % 24) + 24) % 24);
  return formatHourOfDay(new Date(wall).toISOString(), locale, "UTC");
}

type Timed = Readonly<{ item: WorklistItem; start: number; minute: number }>;

type LineVars = CSSProperties &
  Readonly<{
    "--x"?: string;
    "--now"?: string;
    "--rows"?: number;
    "--lane"?: number;
  }>;

/** The line's custom properties, typed so no cast hides a misspelt one. */
function lineVars(vars: LineVars): LineVars {
  return vars;
}

/** Each timed meeting at its start, by start. */
function timedMeetings(day: Worklist, zone: string, dayStart: number): Timed[] {
  const timed: Timed[] = [];
  for (const item of byStart(rowsFrom(day, MEETING))) {
    if (item.occurred_precision === "day" || !item.due_at) continue;
    const start = Date.parse(
      activityPlacedAt(
        { at: item.due_at, precision: item.occurred_precision },
        zone,
      ),
    );
    timed.push({ item, start, minute: minuteOf(start, zone, dayStart) });
  }
  return timed;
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

/** What sets the pills' widths: each meeting's name, time and readiness. */
function widthsKey(timed: readonly Timed[], locale: string): string {
  return [
    locale,
    ...timed.map(({ item }) =>
      [item.id, item.title, item.due_at, isUnprepared(item)].join(":"),
    ),
  ].join("|");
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
  briefOnCard,
  now,
}: Readonly<{
  day: Worklist;
  onOpenMeeting?: (id: string) => void;
  onPrepareMeeting?: (id: string) => void;
  /** The meeting whose brief the card above already offers, so this does not. */
  briefOnCard?: string;
  /** The clock the line marks; the live minute when absent. */
  now?: number;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const titleId = useId();
  const [track, setTrack] = useState<HTMLDivElement | null>(null);
  const liveNow = useNow(now === undefined ? 60_000 : 0);
  const at = now ?? liveNow;
  const dayStart = dayStartOf(at, zone);
  const timed = timedMeetings(day, zone, dayStart);
  const nowMinute = minuteOf(at, zone, dayStart);
  // The line always holds now, so a reader early or late still sees where
  // they stand against the day's meetings.
  const first = Math.min(
    FIRST_HOUR,
    Math.floor((timed[0]?.minute ?? nowMinute) / 60),
    Math.floor(nowMinute / 60),
  );
  const last = Math.max(
    LAST_HOUR,
    Math.ceil(((timed.at(-1)?.minute ?? 0) + 30) / 60),
    Math.ceil((nowMinute + 30) / 60),
  );
  const span = (last - first) * 60;
  const share = (minute: number) =>
    Math.max(0, Math.min(span, minute - first * 60)) / span;
  const x = (minute: number) => `${share(minute) * 100}%`;
  const sized = usePillWidths(track, widthsKey(timed, locale));
  // Until the pills are measured, each draws every face to be measured.
  const slots =
    sized &&
    placePills(
      timed.map(({ item, minute }) => ({
        x: share(minute) * sized.width,
        widths: sized.widths.get(item.id) ?? { named: 0, timed: 0, bare: 0 },
      })),
      sized.width,
    );
  if (timed.length === 0) return null;
  const ahead = timed.filter(({ start }) => start > at);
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
          <NextMeeting
            item={next}
            at={at}
            onPrepare={next.id === briefOnCard ? undefined : onPrepareMeeting}
          />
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
      <div
        ref={setTrack}
        className="hz-day-track"
        style={lineVars({
          "--now": x(nowMinute),
          "--rows": Math.max(0, ...(slots ?? []).map(({ lane }) => lane)) + 1,
        })}
      >
        <div className="hz-day-hours t-caption t-num" aria-hidden="true">
          {hours.map((hour) => (
            <span key={hour} style={lineVars({ "--x": x(hour * 60) })}>
              {hourLabel(hour, locale)}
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
          {timed.map(({ item, start, minute }, index) => {
            const slot = slots?.[index];
            return (
              <li
                key={item.id}
                className={
                  start <= at ? "hz-day-meeting is-past" : "hz-day-meeting"
                }
                data-edge={slot?.opensLeft ? "end" : undefined}
                style={lineVars({
                  "--x": x(minute),
                  "--lane": slot?.lane ?? 0,
                })}
              >
                <span className="hz-day-dot" aria-hidden="true" />
                {/* One pill across face changes, so a focused one keeps focus. */}
                {slot ? (
                  <DayPill
                    key={item.id}
                    item={item}
                    face={slot.face}
                    onOpenMeeting={onOpenMeeting}
                  />
                ) : (
                  FACES.map((face) => (
                    <DayPill
                      key={face}
                      item={item}
                      face={face}
                      onOpenMeeting={onOpenMeeting}
                    />
                  ))
                )}
              </li>
            );
          })}
        </ol>
      </div>
    </section>
  );
}

/**
 * One meeting on the line in the face its room allows. A face without the
 * name makes the time the way in, with the name on hover and focus.
 */
function DayPill({
  item,
  face,
  onOpenMeeting,
}: Readonly<{
  item: WorklistItem;
  face: Face;
  onOpenMeeting?: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const named = face === "named";
  // A bare face drops the badge, so its name and tip say it instead.
  const unsaid =
    face === "bare" && isUnprepared(item) ? t("worklist.needsPrep") : undefined;
  const title = itemTitle(item, t, locale);
  const { ref, trigger, tip } = useTooltip<HTMLSpanElement>(
    unsaid ? `${title} · ${unsaid}` : title,
  );
  // No `aria-describedby`: the control's own name already holds the title.
  const { onPointerEnter, onPointerLeave, onFocus, onBlur } = trigger;
  const raises = named
    ? {}
    : { ref, onPointerEnter, onPointerLeave, onFocus, onBlur };
  const time =
    activityTimeOfDay(
      item.due_at ?? "",
      item.occurred_precision,
      locale,
      zone,
    ) ?? "";
  return (
    <span
      className="hz-day-event"
      data-face={face}
      data-meeting={item.id}
      {...raises}
    >
      {named && <span className="t-caption t-num">{time}</span>}
      <MeetingTitle
        item={item}
        onOpenMeeting={onOpenMeeting}
        shown={named ? undefined : time}
        unsaid={unsaid}
      />
      {face !== "bare" && isUnprepared(item) && (
        <Badge job="status" tone="warning">
          {t("worklist.needsPrep")}
        </Badge>
      )}
      {!named && tip}
    </span>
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
        <Button className="hz-day-prep" onClick={() => onPrepare(item.id)}>
          {t("worklist.verb.open_meeting_brief")}
        </Button>
      )}
    </>
  );
}
