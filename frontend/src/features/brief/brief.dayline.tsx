// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type CSSProperties, useId } from "react";
import { Badge, Button } from "../../design-system/atoms";
import { Eyebrow } from "../../design-system/eyebrow";
import { useTooltip } from "../../design-system/tooltip";
import {
  activityPlacedAt,
  activityStartsIn,
  activityTimeOfDay,
} from "../../format/activitywhen";
import {
  formatNumber,
  formatTimeOfDay,
  formatWallHour,
} from "../../format/format";
import { useNow } from "../../format/now";
import { zoneOffsetMs } from "../../format/timezone";
import { useLocale, usePlural, useT } from "../../i18n";
import { isUnprepared } from "../../lib/meetingreadiness";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import type { Worklist, WorklistItem } from "../../lib/worklisttypes";
import {
  FACES,
  type Face,
  MOST_LANES,
  type PillSlot,
  placePills,
  usePillWidths,
} from "./brief.daylayout";
import { byStart } from "./brief.meetingorder";
import {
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

type Timed = Readonly<{ item: WorklistItem; start: number; minute: number }>;

type LineVars = CSSProperties &
  Readonly<{
    "--x"?: string;
    "--now"?: string;
    "--rows"?: number;
    "--lane"?: number;
    "--pull"?: string;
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

/**
 * The first and last hour the line spans. It always holds now, so a reader
 * early or late still sees where they stand against the day's meetings.
 */
function lineHours(
  timed: readonly Timed[],
  nowMinute: number,
): Readonly<{ first: number; last: number }> {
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
  return { first, last };
}

/** What sets the pills' widths: each meeting's name, time and readiness. */
function widthsKey(
  timed: readonly Timed[],
  locale: string,
  at: number,
): string {
  return [
    locale,
    ...timed.map(({ item, start }) =>
      [item.id, item.title, item.due_at, isUnprepared(item), start <= at].join(
        ":",
      ),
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
  onShowAll,
  briefOnCard,
  now,
}: Readonly<{
  day: Worklist;
  onOpenMeeting?: (id: string) => void;
  onPrepareMeeting?: (id: string) => void;
  /** Shows every meeting as a list; without it no meeting folds off the line. */
  onShowAll?: () => void;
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
  const liveNow = useNow(now === undefined ? 60_000 : 0);
  const at = now ?? liveNow;
  const dayStart = dayStartOf(at, zone);
  const timed = timedMeetings(day, zone, dayStart);
  const nowMinute = minuteOf(at, zone, dayStart);
  const { first, last } = lineHours(timed, nowMinute);
  const span = (last - first) * 60;
  const share = (minute: number) =>
    Math.max(0, Math.min(span, minute - first * 60)) / span;
  const x = (minute: number) => `${share(minute) * 100}%`;
  const { trackRef, sized } = usePillWidths(widthsKey(timed, locale, at));
  // Until the pills are measured, each draws every face to be measured.
  const slots =
    sized &&
    placePills(
      timed.map(({ item, start, minute }) => ({
        x: share(minute) * sized.width,
        widths: sized.widths.get(item.id) ?? { named: 0, timed: 0, bare: 0 },
        past: start <= at,
      })),
      sized.width,
      onShowAll ? MOST_LANES : undefined,
    );
  if (timed.length === 0) return null;
  const ahead = timed.filter(({ start }) => start > at);
  const next = ahead[0]?.item;
  const folded = (slots ?? []).filter((slot) => slot.folded).length;
  const shown = (slots ?? []).filter((slot) => !slot.folded);
  const hours = [];
  for (let hour = first; hour <= last; hour += 2) hours.push(hour);
  return (
    <section className="hz-day" aria-labelledby={titleId}>
      <div className="hz-day-lab">
        <Eyebrow as="h2" size="xsmall" id={titleId}>
          {t("brief.panel.schedule")}
        </Eyebrow>
        {next ? (
          <NextMeeting
            item={next}
            at={at}
            left={plural("brief.schedule.leftToday", ahead.length, {
              count: formatNumber(ahead.length, locale),
            })}
            onPrepare={next.id === briefOnCard ? undefined : onPrepareMeeting}
          />
        ) : (
          <p className="t-caption">{t("brief.schedule.clearRest")}</p>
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
        ref={trackRef}
        className="hz-day-track"
        style={lineVars({
          "--now": x(nowMinute),
          "--rows": Math.max(0, ...shown.map(({ lane }) => lane)) + 1,
        })}
      >
        <div className="hz-day-hours t-caption t-num" aria-hidden="true">
          {hours.map((hour) => (
            <span key={hour} style={lineVars({ "--x": x(hour * 60) })}>
              {formatWallHour(hour, locale)}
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
          {timed.map(({ item, start, minute }, index) => (
            <LineMeeting
              key={item.id}
              item={item}
              at={x(minute)}
              past={start <= at}
              slot={slots?.[index]}
              onOpenMeeting={onOpenMeeting}
            />
          ))}
        </ol>
      </div>
      {onShowAll && folded > 0 && (
        <Button variant="link" className="hz-day-more" onClick={onShowAll}>
          {plural("brief.schedule.folded", folded, {
            count: formatNumber(folded, locale),
          })}
        </Button>
      )}
    </section>
  );
}

/**
 * One meeting's dot on the line and its pill, in the row and face placed for
 * it. Until it is placed, hidden copies draw every face to be measured.
 */
function LineMeeting({
  item,
  at,
  past,
  slot,
  onOpenMeeting,
}: Readonly<{
  item: WorklistItem;
  /** Where on the line it starts, as a share of the line's width. */
  at: string;
  past: boolean;
  slot?: PillSlot;
  onOpenMeeting?: (id: string) => void;
}>) {
  const folded = slot?.folded ?? false;
  return (
    <li
      className={["hz-day-meeting", past && "is-past", folded && "is-folded"]
        .filter(Boolean)
        .join(" ")}
      // A folded meeting is read in the list "+N more" opens.
      aria-hidden={folded || undefined}
      data-edge={slot?.opensLeft ? "end" : undefined}
      style={lineVars({
        "--x": at,
        "--lane": slot?.lane ?? 0,
        "--pull": `${slot?.pull ?? 0}px`,
      })}
    >
      <span className="hz-day-dot" aria-hidden="true" />
      {/* One pill across face changes and measuring, so a focused one keeps
          focus while the line measures again. */}
      {!folded && (
        <DayPill
          item={item}
          face={slot?.face ?? "named"}
          past={past}
          unplaced={!slot}
          onOpenMeeting={onOpenMeeting}
        />
      )}
      {!slot && (
        <span className="hz-day-measure" aria-hidden="true" inert>
          {FACES.map((face) => (
            <DayPill
              key={face}
              item={item}
              face={face}
              past={past}
              onOpenMeeting={onOpenMeeting}
            />
          ))}
        </span>
      )}
    </li>
  );
}

/**
 * One meeting on the line in the face its room allows. A face without the
 * name makes the time the way in, with the name on hover and focus.
 */
function DayPill({
  item,
  face,
  past,
  unplaced = false,
  onOpenMeeting,
}: Readonly<{
  item: WorklistItem;
  face: Face;
  /** Started already, so whether it was prepared no longer matters. */
  past: boolean;
  unplaced?: boolean;
  onOpenMeeting?: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const named = face === "named";
  const needsPrep = !past && isUnprepared(item);
  // A bare face drops the badge, so its name and tip say it instead.
  const unsaid =
    face === "bare" && needsPrep ? t("worklist.needsPrep") : undefined;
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
      data-face={unplaced ? undefined : face}
      data-meeting={unplaced ? undefined : item.id}
      {...raises}
    >
      {named && <span className="t-caption t-num">{time}</span>}
      <MeetingTitle
        item={item}
        onOpenMeeting={onOpenMeeting}
        shown={named ? undefined : time}
        unsaid={unsaid}
      />
      {face !== "bare" && needsPrep && (
        <Badge job="status" tone="warning">
          {t("worklist.needsPrep")}
        </Badge>
      )}
      {!named && tip}
    </span>
  );
}

/**
 * How soon the next meeting starts, how many are left, and the way into its
 * brief. The button names the start, so it reads apart from the line's pills.
 */
function NextMeeting({
  item,
  at,
  left,
  onPrepare,
}: Readonly<{
  item: WorklistItem;
  at: number;
  /** How many meetings are still to come today, the next one among them. */
  left: string;
  onPrepare?: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const moment = { at: item.due_at ?? "", precision: item.occurred_precision };
  const startsIn = activityStartsIn(moment, at, locale);
  const time = activityTimeOfDay(moment.at, moment.precision, locale, zone);
  return (
    <>
      <p className="t-caption">
        {startsIn && `${t("brief.schedule.nextIn", { startsIn })} · `}
        <span className="hz-day-left">{left}</span>
      </p>
      {onPrepare && (
        <Button className="hz-day-prep" onClick={() => onPrepare(item.id)}>
          {time
            ? t("brief.schedule.prepareAt", { time })
            : t("worklist.verb.open_meeting_brief")}
        </Button>
      )}
    </>
  );
}
