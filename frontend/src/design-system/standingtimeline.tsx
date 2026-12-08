// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type RefObject,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import {
  activityHasBegun,
  type OccurredPrecision,
} from "../format/activitywhen";
import { useLocale, usePlural, useT } from "../i18n";
import { Panel, PanelBody } from "./panel";
import type { ReadingTone } from "./readingtone";
import { useScrollRegion } from "./scrollregion";
import { Axis } from "./standingtimeline.axis";
import {
  axisOf,
  axisPct,
  instant,
  type TimelineKind,
} from "./standingtimeline.layout";
import { SidesKey, TimelineControls } from "./standingtimeline.marks";
import { quietGap, stopsOf } from "./standingtimeline.stops";
import type { TimelineStretch } from "./standingtimeline.stretches";
import {
  defaultZoom,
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
}>;

/**
 * One logged item or message on the line: what it was, who it was with and
 * when. Drawn as a small glyph chip, above the axis when they wrote it and
 * below when we did; marks close together share one chip that opens a card
 * of all of them.
 */
export type TimelineMark = Readonly<{
  // The activity's id, which `TimelineEvent.activityIds` names.
  key: string;
  at: string;
  precision: OccurredPrecision;
  kind: keyof typeof TIMELINE_ICON;
  // Which side wrote a message or made a call, by correspondenceSide
  // (lib/messagevoice.ts), not the transport direction.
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

/** The silence before today: a soft band from `from` to today with its
 *  length in words. `tone` is the verdict's when the silence drives it;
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
 * passed through (`stretches`), the silence before today as a band (the
 * caller's `gap`, else the time since they last wrote once it is long), Today
 * as the anchor and what is dated ahead dotted, with hollow markers. Their
 * messages sit above the axis and ours below. At most three stops are named
 * in words; every marker and chip opens a card. A zoom picks how far back it
 * looks, opening wide enough for every event.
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
  history?: TimelineHistory;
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
  const scroller = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLDivElement>(null);
  const canvasPx = useWidth(canvas);
  const region = useScrollRegion(scroller, label);
  const [chosen, setChosen] = useState<TimelineZoom>();
  const today = instant(asOf);
  const begun = [
    ...marks.map((mark) => instant(mark.at)),
    ...stretches.map((stretch) => instant(stretch.from)),
  ];
  const zoom =
    chosen ??
    defaultZoom(
      today,
      // With no event, the logged items are all the line holds, so it opens on them.
      (events.length > 0 ? events : marks).map((e) => instant(e.at)),
      begun,
      !history?.hasNextPage,
    );
  const from = zoomStart(zoom, today, [
    ...events.map((event) => instant(event.at)),
    ...begun,
  ]);
  const older = useOlderHistory(history, zoom === "all" ? null : from);
  const shown = events
    .filter((event) => instant(event.at) >= from)
    .sort((a, b) => instant(a.at) - instant(b.at));
  const axis = axisOf(
    today,
    shown.map((event) => instant(event.at)),
    from,
  );
  const nowPct = axisPct(today, axis);
  useTodayInView(scroller, canvasPx, nowPct);
  const lane = marks
    .filter(
      (mark) =>
        instant(mark.at) >= from &&
        activityHasBegun(mark.at, mark.precision, today, record),
    )
    .sort((a, b) => instant(a.at) - instant(b.at));
  const onLane = new Set(lane.map((mark) => mark.key));
  const markers = shown.filter(
    (event) =>
      !event.activityIds?.length ||
      !event.activityIds.every((id) => onLane.has(id)),
  );
  const pctOf = (at: string) => axisPct(instant(at), axis);
  const empty = events.length === 0 && marks.length === 0;
  const silence = gap ?? quietGap(marks, today, { t, plural, locale });
  return (
    <div className="standing-timeline">
      {!empty && (
        <div className="standing-timeline-head">
          <SidesKey marks={lane} />
          <ZoomBar zoom={zoom} onZoom={setChosen} older={older} />
        </div>
      )}
      <div ref={scroller} className="standing-timeline-scroll" {...region}>
        <div ref={canvas} className="standing-timeline-stage">
          <Axis
            axis={axis}
            nowPct={nowPct}
            gap={silence}
            stretches={stretches}
            record={record}
            canvasPx={canvasPx}
            stops={empty ? [] : stopsOf(shown, silence, { t, locale, record })}
          />
          {empty ? (
            <p className="standing-timeline-empty">
              {t("standing.timeline.empty")}
            </p>
          ) : (
            <TimelineControls
              marks={lane}
              markPcts={lane.map((mark) => pctOf(mark.at))}
              events={markers}
              eventPcts={markers.map((event) => pctOf(event.at))}
              canvasPx={canvasPx}
              nowPct={nowPct}
            />
          )}
        </div>
      </div>
    </div>
  );
}

// The canvas's drawn width, so stops and chips are measured against the room
// they really have; 760px, the design's canvas, until the first layout.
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

const END_SLIVER_PX = 64;

// A canvas wider than its box opens scrolled to today, which is what a reader
// came to see; the past is a swipe back. A sliver left over at the end is
// shown too, and a stop name the left edge would cut is brought in whole
// while today stays in view.
function useTodayInView(
  scroller: RefObject<HTMLDivElement | null>,
  canvasPx: number,
  nowPct: number,
) {
  useLayoutEffect(() => {
    const box = scroller.current;
    const overflow = box ? box.scrollWidth - box.clientWidth : 0;
    if (box && overflow > 0) {
      const today = (nowPct / 100) * box.scrollWidth;
      const left = Math.min(
        overflow,
        Math.max(0, today - box.clientWidth * 0.7),
      );
      const end = overflow - left < END_SLIVER_PX ? overflow : left;
      const cut = [
        ...box.querySelectorAll<HTMLElement>(".standing-timeline-stop-label"),
      ].find(
        (label) =>
          label.offsetLeft < end &&
          label.offsetLeft + label.offsetWidth > end &&
          today + END_SLIVER_PX < label.offsetLeft + box.clientWidth,
      );
      box.scrollLeft = cut ? Math.max(0, cut.offsetLeft - 4) : end;
    }
  }, [scroller, canvasPx, nowPct]);
}
