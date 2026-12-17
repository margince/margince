// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type ComponentProps,
  type RefObject,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import type { ActivityMoment, OccurredPrecision } from "../format/activitywhen";
import { useLocale, useT } from "../i18n";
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
import { axisPct, instant, type TimelineKind } from "./standingtimeline.layout";
import {
  chipSpots,
  laneOf,
  markerSpots,
  SidesKey,
  TimelineControls,
} from "./standingtimeline.marks";
import { useMeasureCaption } from "./standingtimeline.measure";
import { stopsOf } from "./standingtimeline.stops";
import type { TimelineStretch } from "./standingtimeline.stretches";
import { wavePaths } from "./standingtimeline.wave";
import {
  chipAnchors,
  type LineWindow,
  lineWindow,
  overdueLine,
  placed,
  saysNothing,
  unchipped,
} from "./standingtimeline.window";
import {
  defaultZoom,
  narrowOpening,
  sameWindows,
  type TimelineZoom,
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
  // Whether `at` is a day or an instant, which decides the zone it is read in.
  precision: OccurredPrecision;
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
 * when. It is a small glyph chip, above the axis when it came in and below
 * when it went out. A meeting or note that went neither way sits on the axis.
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
  // How it went when that is not plainly "it happened" ("No-show"). The word
  // names it to a screen reader and in its card, so the tone is never the only sign.
  state?: Readonly<{ word: string; tone?: TimelineMarkTone }>;
}>;

/** A mark's tone: `warning` for a meeting nobody came to, `muted` for one
 *  called off. */
export type TimelineMarkTone = "warning" | "muted";

export type { TimelineStretch } from "./standingtimeline.stretches";

/** A silence: a hairline on the day `from` with its length in words beside
 *  it. It runs to today unless `to` ends it. `tone` is the verdict's when the
 *  silence drives it; absent, it is the amber of waiting. */
export type TimelineGap = Readonly<{
  from: string;
  to?: string;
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
 * The record's time on one dated axis. The past is solid, cut into its
 * `stretches`. A silence is a hairline where it began
 * (`gap`, the caller's own rule). Today anchors it, and what lies ahead
 * is dotted. What came in sits above the axis and what went out below. At most
 * three stops are named; every marker and chip opens a card.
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
  axisName,
  bookedName,
  countMarkers,
  narrowZoom,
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
  // The key's name for the marks on the axis, on a line that holds one kind.
  axisName?: string;
  // The key's entry for the hollow ring of a date ahead; absent, no entry.
  bookedName?: string;
  // Whether a marker standing for several dates writes how many, as a chip does.
  countMarkers?: boolean;
  // The zoom a narrow pane opens on when the default is wider, so chips
  // there do not fold into a few. The reader's own choice still wins.
  narrowZoom?: TimelineZoom;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const canvas = useRef<HTMLDivElement>(null);
  const root = useRef<HTMLDivElement>(null);
  const sheen = useRef<HTMLSpanElement>(null);
  const pending = history?.isPending === true;
  const canvasPx = useWidth(canvas);
  const measure = useMeasureCaption(canvas, !pending);
  const [chosen, setChosen] = useState<TimelineZoom>();
  const today = instant(asOf);
  const begun = [
    ...marks.map((mark) => placed(mark, record)),
    ...stretches.map((stretch) => instant(stretch.from)),
  ];
  const whole = !history?.hasNextPage;
  const windowOf = (zoom: TimelineZoom) =>
    lineWindow(zoom, { events, marks, begun, today, record, whole });
  const windows: Record<TimelineZoom, LineWindow> = {
    month: windowOf("month"),
    quarter: windowOf("quarter"),
    year: windowOf("year"),
    all: windowOf("all"),
  };
  const same = sameWindows((zoom) => windows[zoom].reach);
  const opening = defaultZoom(
    today,
    // With no event, the logged items are all the line holds, so it opens on them.
    (events.length > 0 ? events : marks).map((e) => placed(e, record)),
    begun,
    whole,
  );
  const wanted = chosen ?? narrowOpening(opening, narrowZoom, canvasPx);
  // A zoom that shows what a narrower one does stands for that one.
  const zoom = same[wanted] ?? wanted;
  const { from, shown, lane, axis } = windows[zoom];
  // A silence that ended before the range has nothing on it to mark.
  const silence =
    gap?.to && instant(gap.to) < axis.range.start ? undefined : gap;
  const older = useOlderHistory(history, zoom === "all" ? null : from);
  const nowPct = axisPct(today, axis);
  const markers = unchipped(shown, lane);
  const pctOf = (moment: ActivityMoment) =>
    axisPct(placed(moment, record), axis);
  const empty = events.length === 0 && marks.length === 0;
  const spots = markerSpots(
    markers,
    markers.map((event) => pctOf(event)),
    canvasPx,
  );
  const chips = chipSpots(
    lane,
    lane.map((mark) => pctOf(mark)),
    spots.map((spot) => spot.px),
    canvasPx,
    nowPct,
  );
  const overdueAt = overdueLine(shown, markers, spots, {
    today,
    record,
    canvasPx,
    pctOf,
  });
  // A marker on today's day takes the axis there; Today's hairline still marks it.
  const crowded = markers.some(
    (event) =>
      (Math.abs(pctOf(event) - nowPct) / 100) * canvasPx < TODAY_DOT_PX,
  );
  const blank = !empty && saysNothing(shown, lane, silence, axis.range.start);
  useTimelineBuild(canvas, pending, zoom);
  useBonesSheen(root, sheen, pending);
  return (
    // biome-ignore lint/a11y/useSemanticElements: a fieldset is a form's group; this one names a drawn line and its controls
    <div
      ref={root}
      className="standing-timeline"
      role="group"
      aria-label={label}
      aria-busy={pending || undefined}
      data-pending={pending ? "" : undefined}
    >
      <LineHead
        pending={pending}
        empty={empty}
        marks={marks}
        axisName={axisName}
        bookedName={bookedName}
        shown={shown}
        zoom={zoom}
        same={same}
        onZoom={setChosen}
        older={older}
      />
      <div className="standing-timeline-frame">
        <div ref={canvas} className="standing-timeline-stage">
          {pending ? (
            <TimelineStageBones />
          ) : (
            <>
              <Wave
                marks={lane}
                markPcts={lane.map((mark) => pctOf(mark))}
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
                anchors={chipAnchors(shown, lane, chips)}
              />
              <BlankNote empty={empty} blank={blank} />
              {!empty && (
                <TimelineControls
                  marks={lane}
                  chips={chips}
                  events={markers}
                  spots={spots}
                  today={today}
                  record={record}
                  countMarkers={countMarkers}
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

// The key and the zoom over the stage; their bones while the rows are read.
function LineHead({
  pending,
  empty,
  marks,
  axisName,
  bookedName,
  shown,
  ...zoomBar
}: Readonly<
  {
    pending: boolean;
    empty: boolean;
    marks: readonly TimelineMark[];
    axisName?: string;
    bookedName?: string;
    shown: readonly TimelineEvent[];
  } & ComponentProps<typeof ZoomBar>
>) {
  if (pending) {
    return (
      <div className="standing-timeline-head">
        <TimelineHeadBones />
      </div>
    );
  }
  if (empty) {
    return null;
  }
  return (
    <div className="standing-timeline-head">
      <SidesKey
        marks={marks}
        axisName={axisName}
        bookedName={
          shown.some((event) => event.kind === "ahead") ? bookedName : undefined
        }
      />
      <ZoomBar {...zoomBar} />
    </div>
  );
}

// A record with nothing dated, or a zoom that holds nothing, says so rather
// than drawing a bare axis.
function BlankNote({
  empty,
  blank,
}: Readonly<{ empty: boolean; blank: boolean }>) {
  const t = useT();
  if (!empty && !blank) {
    return null;
  }
  return (
    <p className="standing-timeline-empty">
      {t(empty ? "standing.timeline.empty" : "standing.timeline.emptyRange")}
    </p>
  );
}

// The stage's own geometry, which standingtimeline.css sets: its height, the
// axis between the lanes, and how far a side's hill may reach toward its chips.
const STAGE_PX = 132;
const AXIS_PX = 66;
const WAVE_PX = 30;
// Nearer Today than this, a marker would sit on Today's point.
const TODAY_DOT_PX = 14;

// The conversation's shape behind the lanes, drawn for the eye. Every mark is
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
          <path d={paths[side].area} fill={`url(#${id}-${side})`} />
          <path
            className="standing-timeline-wave-crest"
            d={paths[side].crest}
          />
        </g>
      ))}
    </svg>
  );
}

// Stops and chips are measured against the room they have, so the line keeps
// its box's width; 760px stands in until the first layout.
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
