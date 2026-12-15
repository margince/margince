// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Fragment, useRef, useState } from "react";
import { formatNumber } from "../format/format";
import { formatTimeOfDay, formatWallHour } from "../format/format.dates";
import { useNow } from "../format/now";
import { useLocale, usePlural, useT } from "../i18n";
import { usePeek } from "./peek";
import { within } from "./standingtimeline.axis";
import { useDrawOnce } from "./standingtimeline.build";
import {
  type DayMark,
  type DayScale,
  dayPlaces,
  dayScale,
  hourLabelsShown,
  hourTicks,
  spentBy,
} from "./standingtimeline.dayscale";
import { groupMarks, instant, pct } from "./standingtimeline.layout";
import { LaneKey, MarkChip, markRow } from "./standingtimeline.marks";
import {
  type MeasureCaption,
  useMeasureCaption,
} from "./standingtimeline.measure";
import { useWidth, Wave } from "./standingtimeline.stage";
import "./standingtimeline.scales.css";

export type DayLineProps = Readonly<{
  scale: "day";
  items: readonly DayMark[];
  // The instant the plan was read at; now moves on from it each minute.
  asOf: string;
  // The zone whose wall clock the hours are read on.
  record: string;
  label: string;
  // Said in place of the plan when it holds nothing.
  empty?: string;
}>;

// Under this width the stage shows the hours ahead, not the whole day.
const NARROW_PX = 480;
const MINUTE_MS = 60_000;
// Nothing on today's plan holds back from now: its future is drawn too.
const NO_NOW_CLEARANCE = Number.POSITIVE_INFINITY;

const DAY_LANE = {
  theirs: "standing.day.theirs",
  ours: "standing.day.ours",
} as const;

/** Today in hours: theirs above the axis, ours below, now a line that moves
 *  each minute; late and untimed items wait in groups at the edges. */
export function DayLine({ items, asOf, record, label, empty }: DayLineProps) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const frame = useRef<HTMLDivElement>(null);
  const stage = useRef<HTMLDivElement>(null);
  const framePx = useWidth(frame);
  const canvasPx = useWidth(stage);
  const measure = useMeasureCaption(stage, true);
  const now = useMovingNow(asOf);
  const { late, anyTime, timed } = dayPlaces(items);
  const scale = dayScale(
    now,
    record,
    timed.map((item) => instant(item.at)),
    framePx < NARROW_PX,
  );
  const pxOf = (item: DayMark) =>
    (pct(instant(item.at), scale.range) / 100) * canvasPx;
  useDrawOnce(frame, items.length > 0);
  return (
    // biome-ignore lint/a11y/useSemanticElements: a fieldset is a form's group; this one names a drawn line and its controls
    <div
      className="standing-timeline"
      data-scale="day"
      role="group"
      aria-label={label}
    >
      {items.length > 0 && (
        <div className="standing-timeline-head">
          <LaneKey
            entries={[
              { lane: "theirs", name: t(DAY_LANE.theirs), glyph: "meeting" },
              { lane: "ours", name: t(DAY_LANE.ours), glyph: "task" },
            ]}
          />
        </div>
      )}
      <div
        ref={frame}
        className="standing-timeline-frame standing-timeline-row"
      >
        {late.length > 0 && (
          <EdgeStack
            tone="late"
            members={late}
            text={plural("standing.day.late", late.length, {
              count: formatNumber(late.length, locale),
            })}
          />
        )}
        <div ref={stage} className="standing-timeline-stage">
          <Wave
            points={timed.map((item) => ({ side: item.side, px: pxOf(item) }))}
            canvasPx={canvasPx}
            endPx={canvasPx}
          />
          <DayCanvas
            scale={scale}
            zone={record}
            now={now}
            canvasPx={canvasPx}
            measure={measure}
          />
          {items.length === 0 && empty && (
            <p className="standing-timeline-empty">{empty}</p>
          )}
          <DayChips timed={timed} pxOf={pxOf} canvasPx={canvasPx} now={now} />
        </div>
        {anyTime.length > 0 && (
          <EdgeStack
            tone="any"
            members={anyTime}
            text={plural("standing.day.anyTime", anyTime.length, {
              count: formatNumber(anyTime.length, locale),
            })}
          />
        )}
      </div>
    </div>
  );
}

// Where now stands: `asOf`, moved on by the minutes since it was read.
function useMovingNow(asOf: string): number {
  const tick = useNow(MINUTE_MS);
  const [origin, setOrigin] = useState({ asOf, tick });
  if (origin.asOf !== asOf) {
    setOrigin({ asOf, tick });
  }
  const moved = origin.asOf === asOf ? tick - origin.tick : 0;
  return instant(asOf) + Math.max(moved, 0);
}

// Each side's timed items as chips, grouped where they would touch, in time
// order so Tab walks the day as it reads.
function DayChips({
  timed,
  pxOf,
  canvasPx,
  now,
}: Readonly<{
  timed: readonly DayMark[];
  pxOf: (item: DayMark) => number;
  canvasPx: number;
  now: number;
}>) {
  const t = useT();
  const chips = (["theirs", "ours"] as const).flatMap((lane) => {
    const onLane = timed.filter((item) => item.side === lane);
    return groupMarks(
      onLane.map((item) => (pxOf(item) / canvasPx) * 100),
      canvasPx,
      NO_NOW_CLEARANCE,
    ).map((group) => ({
      lane,
      px: group.px,
      members: group.members.flatMap((at) => onLane[at] ?? []),
    }));
  });
  return (
    <div className="standing-timeline-marks">
      {chips
        .sort((a, b) => a.px - b.px)
        .map(({ lane, px, members }) => (
          <MarkChip
            key={members[0]?.key}
            lane={lane}
            px={px}
            members={members}
            spent={spentBy(members, now)}
            laneName={t(DAY_LANE[lane])}
          />
        ))}
    </div>
  );
}

// One button per edge group; its card lists every item, uncapped.
function EdgeStack({
  tone,
  text,
  members,
}: Readonly<{
  tone: "late" | "any";
  text: string;
  members: readonly DayMark[];
}>) {
  const { ref, props, panel, open } = usePeek<HTMLButtonElement>({
    content: { head: text, items: members.map(markRow) },
    pressOpens: true,
  });
  return (
    <>
      <button
        ref={ref}
        type="button"
        className="standing-timeline-stack"
        data-tone={tone}
        aria-haspopup="true"
        aria-expanded={open}
        {...props}
      >
        {text}
      </button>
      {panel}
    </>
  );
}

// Drawn for the eye: the chips beside it are the controls. Hour names give
// way to now's time and to each other.
function DayCanvas({
  scale,
  zone,
  now,
  canvasPx,
  measure,
}: Readonly<{
  scale: DayScale;
  zone: string;
  now: number;
  canvasPx: number;
  measure: MeasureCaption;
}>) {
  const { locale } = useLocale();
  const nowPct = pct(now, scale.range);
  const nowWord = formatTimeOfDay(new Date(now).toISOString(), locale, zone);
  const nowWidth = measure(nowWord, true);
  const nowLeft = within(
    (nowPct / 100) * canvasPx - nowWidth / 2,
    nowWidth,
    canvasPx,
  );
  const ticks = hourTicks(scale, zone);
  const names = ticks.map((tick) => formatWallHour(tick.hour, locale));
  const lefts = hourLabelsShown(
    ticks.map((tick, index) => ({
      px: (tick.pct / 100) * canvasPx,
      width: measure(names[index] ?? ""),
    })),
    canvasPx,
    [[nowLeft, nowLeft + nowWidth]],
  );
  return (
    <div className="standing-timeline-canvas" aria-hidden="true">
      <span
        className="standing-timeline-spent"
        style={{ width: `${nowPct}%` }}
      />
      <span
        className="standing-timeline-spine is-past"
        style={{ width: `${nowPct}%` }}
      />
      <span
        className="standing-timeline-spine is-ahead"
        style={{ left: `${nowPct}%` }}
      />
      {ticks.map((tick, index) => {
        const left = lefts[index];
        return (
          <Fragment key={tick.hour}>
            <span
              className="standing-timeline-hour"
              style={{ left: `${tick.pct}%` }}
            />
            {left !== null && left !== undefined && (
              <span
                className="standing-timeline-tick-label"
                style={{ left: `${left}px` }}
              >
                {names[index]}
              </span>
            )}
          </Fragment>
        );
      })}
      <span
        className="standing-timeline-now"
        data-line=""
        style={{ left: `${nowPct}%` }}
      />
      <span
        className="standing-timeline-today"
        style={{ left: `${nowLeft}px` }}
      >
        {nowWord}
      </span>
    </div>
  );
}
