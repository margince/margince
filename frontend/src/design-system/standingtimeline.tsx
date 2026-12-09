// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type RefObject,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import {
  activityHasBegun,
  type OccurredPrecision,
} from "../format/activitywhen";
import { useLocale, usePlural, useT } from "../i18n";
import {
  TimelineHeadBones,
  TimelineStageBones,
  useBonesSheen,
} from "./focuscard.skeleton";
import { Panel, PanelBody } from "./panel";
import type { PeekItem } from "./peek";
import type { ReadingTone } from "./readingtone";
import { Axis } from "./standingtimeline.axis";
import { useTimelineBuild } from "./standingtimeline.build";
import {
  axisOf,
  axisPct,
  instant,
  type TimelineKind,
} from "./standingtimeline.layout";
import {
  laneOf,
  markerSpots,
  SidesKey,
  TimelineControls,
} from "./standingtimeline.marks";
import { useMeasureCaption } from "./standingtimeline.measure";
import { quietGap, stopsOf } from "./standingtimeline.stops";
import type { TimelineStretch } from "./standingtimeline.stretches";
import { wavePaths } from "./standingtimeline.wave";
import {
  defaultZoom,
  sameWindows,
  type TimelineZoom,
  zoomStart,
} from "./standingtimeline.zoom";
import {
  type TimelineHistory,
  useOlderHistory,
  ZoomBar,
} from "./standingtimeline.zoombar";
import type { TIMELINE_ICON } from "./timelineentry";
import "./standingtimeline.css";
import "./standingtimeline.motion.css";

/**
 * What a marker says. `done` happened, `late` was owed and slipped, and
 * `last` is the newest contact. `ahead` is dated and has not happened. `end`
 * closes the record's horizon (an expected close, a target end).
 */
export type TimelineEventKind = TimelineKind;

export type TimelineEvent = Readonly<{
  key: string;
  // An ISO date or instant; it places the marker.
  at: string;
  title: string;
  // Formatted by the caller ("3 Jun · meeting").
  sub?: string;
  kind: TimelineEventKind;
  // The logged items this event stands for: while their chips are on the
  // line, the event draws no marker of its own.
  activityIds?: readonly string[];
  // A deal's result on the day it was decided: drawn as a flag, not a dot.
  outcome?: "won" | "lost";
  // What the event is in one or two words ("Close", "Meeting"): its name on
  // the line when the title is too long to stand there.
  noun?: string;
  // Where pressing the event's title in its card goes.
  href?: string;
  // What the event stands for, listed in its card in place of its own line:
  // the deals that close that day. The card's head then names the event.
  rows?: readonly PeekItem[];
}>;

/**
 * One logged item or message on the line: what it was, who it was with and
 * when. Drawn as a small glyph chip, above the axis when it came in and below
 * when it went out; a meeting or note that went neither way sits on the axis.
 * Marks close together share one chip that opens a card of all of them.
 */
export type TimelineMark = Readonly<{
  // The activity's id, which `TimelineEvent.activityIds` names.
  key: string;
  at: string;
  precision: OccurredPrecision;
  kind: keyof typeof TIMELINE_ICON;
  // Which side wrote a message or made a call, by correspondenceSide
  // (lib/messagevoice.ts), not the transport direction; absent, neither did.
  side?: "ours" | "theirs";
  // The kind in words ("Email"), the card's head for a lone mark.
  what: string;
  // The subject, or the kind when it has none.
  title: string;
  // Who it was with and which way ("From Dana Reyes"); absent when the row
  // names nobody.
  detail?: string;
  // The date, formatted by the caller in the record's zone.
  when: string;
  // Where pressing the title goes (the History tab).
  onOpen?: () => void;
}>;

export type { TimelineStretch } from "./standingtimeline.stretches";

/** The silence before today: a hairline on the day `from` with its length
 *  in words beside it. `tone` is the verdict's when the silence drives it;
 *  absent, it is the amber of waiting. */
export type TimelineGap = Readonly<{
  from: string;
  title: string;
  sub?: string;
  tone?: ReadingTone;
}>;

/**
 * The dated line as the head of a record's History: one titled pane over the
 * chronology. A record with nothing dated on it draws no pane at all.
 */
export function StandingTimelinePanel(
  props: Parameters<typeof StandingTimeline>[0],
) {
  const t = useT();
  if (props.events.length === 0 && (props.marks ?? []).length === 0) {
    return null;
  }
  return (
    <Panel title={t("standing.timeline.title")}>
      <PanelBody>
        <StandingTimeline {...props} />
      </PanelBody>
    </Panel>
  );
}

/**
 * The record's time on one dated axis: the past solid, cut into the stages it
 * passed through (`stretches`), the silence before today as a hairline where
 * it began (the caller's `gap`, else the time since they last wrote once it is
 * long), Today as the anchor and what is dated ahead dotted, with hollow markers. What came
 * in sits above the axis, what went out below, a meeting or note on it. At
 * most three stops are named in words, each on a leader to its point; every
 * marker and chip opens a card. A zoom picks how far back it looks, opening
 * wide enough for every event.
 */
export function StandingTimeline({
  events,
  asOf,
  record,
  gap,
  label,
  marks = [],
  stretches = [],
  history,
}: Readonly<{
  events: readonly TimelineEvent[];
  // Logged items and messages to draw as chips, those inside the zoom's span;
  // on All time the earliest one starts the axis.
  marks?: readonly TimelineMark[];
  // While `isPending`, no page of rows is on hand: the line draws its bones.
  history?: TimelineHistory & Readonly<{ isPending?: boolean }>;
  // The stages or phases the record passed through, oldest first.
  stretches?: readonly TimelineStretch[];
  // The instant the record was read at: where today stands. Never the clock.
  asOf: string;
  // The record zone, which says what date today is for a date-only mark.
  record: string;
  gap?: TimelineGap;
  // What the axis is a history of, for a screen reader.
  label: string;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const canvas = useRef<HTMLDivElement>(null);
  const root = useRef<HTMLDivElement>(null);
  const sheen = useRef<HTMLSpanElement>(null);
  const pending = history?.isPending === true;
  const canvasPx = useWidth(canvas);
  const measure = useMeasureCaption(canvas);
  const [chosen, setChosen] = useState<TimelineZoom>();
  const today = instant(asOf);
  const begun = [
    ...marks.map((mark) => instant(mark.at)),
    ...stretches.map((stretch) => instant(stretch.from)),
  ];
  const whole = !history?.hasNextPage;
  const windowOf = (zoom: TimelineZoom) => {
    const from = zoomStart(zoom, today, [
      ...events.map((event) => instant(event.at)),
      ...begun,
    ]);
    const shown = events
      .filter((event) => instant(event.at) >= from)
      .sort((a, b) => instant(a.at) - instant(b.at));
    const lane = marks
      .filter(
        (mark) =>
          instant(mark.at) >= from &&
          activityHasBegun(mark.at, mark.precision, today, record),
      )
      .sort((a, b) => instant(a.at) - instant(b.at));
    const axis = axisOf(
      today,
      shown.map((event) => instant(event.at)),
      from,
    );
    // All time still pages older rows in until the history is whole, so it
    // differs from every narrower zoom until then.
    const reach =
      zoom === "all" && !whole
        ? "older"
        : `${axis.range.start}:${axis.range.end}:${axis.far}:${shown.length}:${lane.length}`;
    return { from, shown, lane, axis, reach };
  };
  const windows: Record<TimelineZoom, ReturnType<typeof windowOf>> = {
    month: windowOf("month"),
    quarter: windowOf("quarter"),
    year: windowOf("year"),
    all: windowOf("all"),
  };
  const same = sameWindows((zoom) => windows[zoom].reach);
  const wanted =
    chosen ??
    defaultZoom(
      today,
      // With no event, the logged items are all the line holds, so it opens on them.
      (events.length > 0 ? events : marks).map((e) => instant(e.at)),
      begun,
      whole,
    );
  // A zoom that shows what a narrower one does stands for that one.
  const zoom = same[wanted] ?? wanted;
  const { from, shown, lane, axis } = windows[zoom];
  const older = useOlderHistory(history, zoom === "all" ? null : from);
  const nowPct = axisPct(today, axis);
  const onLane = new Set(lane.map((mark) => mark.key));
  const markers = shown.filter(
    (event) =>
      !event.activityIds?.length ||
      !event.activityIds.every((id) => onLane.has(id)),
  );
  const pctOf = (at: string) => axisPct(instant(at), axis);
  const empty = events.length === 0 && marks.length === 0;
  // A decided record waits on nobody, so it draws no silence of its own.
  const decided = events.some((event) => event.outcome !== undefined);
  const silence =
    gap ??
    (decided ? undefined : quietGap(marks, today, { t, plural, locale }));
  // The longest-owed slipped date on the line: from it to today is overdue.
  const overdue = shown.find(
    (event) => event.kind === "late" && instant(event.at) <= today,
  );
  const spots = markerSpots(
    markers,
    markers.map((event) => pctOf(event.at)),
    canvasPx,
  );
  // The overdue line stands where the marker holding its event does.
  const overdueSpot = spots.find(({ members }) =>
    members.some((index) => markers[index] === overdue),
  );
  const overdueAt = overdue && {
    key: overdue.key,
    pct:
      overdueSpot && canvasPx > 0
        ? (overdueSpot.px / canvasPx) * 100
        : pctOf(overdue.at),
  };
  // A marker on today's day takes the axis there; Today's hairline still marks it.
  const crowded = markers.some(
    (event) =>
      (Math.abs(pctOf(event.at) - nowPct) / 100) * canvasPx < TODAY_DOT_PX,
  );
  // A zoom that holds nothing says so, rather than drawing a bare axis; a
  // silence that began before it already says so in its own words.
  const blank =
    !empty &&
    lane.length === 0 &&
    shown.length === 0 &&
    !(silence && instant(silence.from) < axis.range.start);
  useTimelineBuild(canvas, pending, zoom);
  useBonesSheen(root, sheen, pending);
  return (
    <div
      ref={root}
      className="standing-timeline"
      role="group"
      aria-label={label}
      aria-busy={pending || undefined}
      data-pending={pending ? "" : undefined}
    >
      {pending ? (
        <div className="standing-timeline-head">
          <TimelineHeadBones />
        </div>
      ) : (
        !empty && (
          <div className="standing-timeline-head">
            <SidesKey marks={marks} />
            <ZoomBar zoom={zoom} same={same} onZoom={setChosen} older={older} />
          </div>
        )
      )}
      <div className="standing-timeline-frame">
        <div ref={canvas} className="standing-timeline-stage">
          {pending ? (
            <TimelineStageBones />
          ) : (
            <>
              <Wave
                marks={lane}
                markPcts={lane.map((mark) => pctOf(mark.at))}
                canvasPx={canvasPx}
                nowPct={nowPct}
              />
              <Axis
                axis={axis}
                nowPct={nowPct}
                gap={silence}
                overdue={overdueAt}
                todayCrowded={crowded}
                stretches={stretches}
                record={record}
                canvasPx={canvasPx}
                stops={
                  empty ? [] : stopsOf(shown, silence, { t, locale, record })
                }
                measure={measure}
              />
              {(empty || blank) && (
                <p className="standing-timeline-empty">
                  {t(
                    empty
                      ? "standing.timeline.empty"
                      : "standing.timeline.emptyRange",
                  )}
                </p>
              )}
              {!empty && (
                <TimelineControls
                  marks={lane}
                  markPcts={lane.map((mark) => pctOf(mark.at))}
                  events={markers}
                  spots={spots}
                  canvasPx={canvasPx}
                  nowPct={nowPct}
                  today={today}
                  record={record}
                />
              )}
            </>
          )}
        </div>
      </div>
      {pending && (
        <span ref={sheen} className="focus-bones-sheen" aria-hidden="true" />
      )}
    </div>
  );
}

// The stage's own geometry, which standingtimeline.css sets: its height, the
// axis between the lanes, and how far a side's hill may reach toward its chips.
const STAGE_PX = 132;
const AXIS_PX = 66;
const WAVE_PX = 30;
// Nearer Today than this, a marker would sit on Today's point.
const TODAY_DOT_PX = 14;

// The conversation's shape behind the lanes, drawn for the eye: every mark is
// also a chip a reader can reach, so the wave says nothing they cannot.
function Wave({
  marks,
  markPcts,
  canvasPx,
  nowPct,
}: Readonly<{
  marks: readonly TimelineMark[];
  markPcts: readonly number[];
  canvasPx: number;
  nowPct: number;
}>) {
  // A fragment id may not carry the colons useId writes.
  const id = useId().replace(/[^\w-]/g, "");
  // A meeting or note went neither way, so it adds to neither side's hill.
  const paths = wavePaths(
    marks.flatMap((mark, index) => {
      const side = laneOf(mark);
      return side === "axis"
        ? []
        : [{ side, px: ((markPcts[index] ?? 0) / 100) * canvasPx }];
    }),
    canvasPx,
    (nowPct / 100) * canvasPx,
    AXIS_PX,
    WAVE_PX,
  );
  if (!paths) {
    return null;
  }
  return (
    <svg
      className="standing-timeline-wave"
      viewBox={`0 0 ${canvasPx} ${STAGE_PX}`}
      preserveAspectRatio="none"
      aria-hidden="true"
    >
      {(["theirs", "ours"] as const).map((side) => (
        <g key={side} data-side={side}>
          <linearGradient
            id={`${id}-${side}`}
            x1="0"
            x2="0"
            y1={side === "theirs" ? "0" : "1"}
            y2={side === "theirs" ? "1" : "0"}
          >
            <stop offset="0" className="standing-timeline-wave-top" />
            <stop offset="1" className="standing-timeline-wave-base" />
          </linearGradient>
          <path
            className="standing-timeline-wave-area"
            d={paths[side].area}
            fill={`url(#${id}-${side})`}
          />
          <path
            className="standing-timeline-wave-crest"
            d={paths[side].crest}
          />
        </g>
      ))}
    </svg>
  );
}

// The canvas's drawn width, which is its box's: the line always fits the box
// it is given, and stops and chips are measured against the room they really
// have. 760px, the design's canvas, until the first layout.
function useWidth(target: RefObject<HTMLDivElement | null>): number {
  const [width, setWidth] = useState(760);
  useLayoutEffect(() => {
    const node = target.current;
    if (!node || typeof ResizeObserver === "undefined") {
      return;
    }
    const observer = new ResizeObserver(([entry]) => {
      if (entry && entry.contentRect.width > 0) {
        setWidth(entry.contentRect.width);
      }
    });
    observer.observe(node);
    return () => observer.disconnect();
  }, [target]);
  return width;
}
