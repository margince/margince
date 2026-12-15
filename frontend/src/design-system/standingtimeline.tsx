// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ComponentProps, useRef, useState } from "react";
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
import { DayLine, type DayLineProps } from "./standingtimeline.day";
import { axisPct, instant, type TimelineKind } from "./standingtimeline.layout";
import {
  laneOf,
  markerSpots,
  SidesKey,
  TimelineControls,
} from "./standingtimeline.marks";
import { useMeasureCaption } from "./standingtimeline.measure";
import { useWidth, Wave } from "./standingtimeline.stage";
import { stopsOf } from "./standingtimeline.stops";
import type { TimelineStretch } from "./standingtimeline.stretches";
import { WeekLine, type WeekLineProps } from "./standingtimeline.week";
import {
  type LineWindow,
  lineWindow,
  overdueLine,
  placed,
  saysNothing,
  unchipped,
} from "./standingtimeline.window";
import {
  defaultZoom,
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
  // Where pressing the title goes (the History tab), as a handler or a link.
  onOpen?: () => void;
  href?: string;
  // The one thing pressing the title does ("Open brief"), said beside it.
  action?: string;
  // A meeting not yet prepared for: its chip is an amber hollow ring.
  needsPrep?: boolean;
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

export type { DayMark } from "./standingtimeline.dayscale";
export type { WeekDay, WeekOutcome } from "./standingtimeline.weekscale";

/**
 * The dated line as the head of a record's History: one titled pane over the
 * chronology. A record with nothing dated on it draws no pane at all.
 */
export function StandingTimelinePanel(props: RecordLineProps) {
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

/** A record's line: its history, under the zoom the reader picks. */
export type RecordLineProps = Parameters<typeof RecordLine>[0];
export type { DayLineProps } from "./standingtimeline.day";
export type { WeekLineProps } from "./standingtimeline.week";

/** Time on one axis: a record's history by default, today in hours with
 *  `scale="day"`, a closed week in days with `scale="week"`. */
export function StandingTimeline(
  props: RecordLineProps | DayLineProps | WeekLineProps,
) {
  if (props.scale === "day") {
    return <DayLine {...props} />;
  }
  if (props.scale === "week") {
    return <WeekLine {...props} />;
  }
  return <RecordLine {...props} />;
}

/**
 * The record's time on one dated axis. The past is solid, cut into its
 * `stretches`. The silence before today is a hairline where it began
 * (`gap`, the caller's own rule). Today anchors it, and what lies ahead
 * is dotted. What came in sits above the axis and what went out below. At most
 * three stops are named; every marker and chip opens a card.
 */
function RecordLine({
  events,
  asOf,
  record,
  gap,
  label,
  marks = [],
  stretches = [],
  history,
}: Readonly<{
  scale?: undefined;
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
  const wanted =
    chosen ??
    defaultZoom(
      today,
      // With no event, the logged items are all the line holds, so it opens on them.
      (events.length > 0 ? events : marks).map((e) => placed(e, record)),
      begun,
      whole,
    );
  // A zoom that shows what a narrower one does stands for that one.
  const zoom = same[wanted] ?? wanted;
  const { from, shown, lane, axis } = windows[zoom];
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
  const blank = !empty && saysNothing(shown, lane, gap, axis.range.start);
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
                points={lane.flatMap((mark) => {
                  // A meeting or note went neither way, so it adds to neither side's hill.
                  const side = laneOf(mark);
                  return side === "axis"
                    ? []
                    : [{ side, px: (pctOf(mark) / 100) * canvasPx }];
                })}
                canvasPx={canvasPx}
                endPx={(nowPct / 100) * canvasPx}
              />
              <Axis
                axis={axis}
                nowPct={nowPct}
                gap={gap}
                overdue={overdueAt}
                todayCrowded={crowded}
                stretches={stretches}
                record={record}
                canvasPx={canvasPx}
                stops={empty ? [] : stopsOf(shown, gap, { t, locale, record })}
                measure={measure}
              />
              <BlankNote empty={empty} blank={blank} />
              {!empty && (
                <TimelineControls
                  marks={lane}
                  markPcts={lane.map((mark) => pctOf(mark))}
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

// The key and the zoom over the stage; their bones while the rows are read.
function LineHead({
  pending,
  empty,
  marks,
  ...zoomBar
}: Readonly<
  {
    pending: boolean;
    empty: boolean;
    marks: readonly TimelineMark[];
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
      <SidesKey marks={marks} />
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

// Nearer Today than this, a marker would sit on Today's point.
const TODAY_DOT_PX = 14;
