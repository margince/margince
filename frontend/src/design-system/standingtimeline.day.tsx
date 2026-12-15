// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Fragment, type ReactNode, type RefObject, useRef } from "react";
import { formatNumber } from "../format/format";
import { formatTimeOfDay, formatWallHour } from "../format/format.dates";
import { useLocale, usePlural, useT } from "../i18n";
import { TimelineStageBones, useBonesSheen } from "./focuscard.skeleton";
import { usePeek } from "./peek";
import { within } from "./standingtimeline.axis";
import { useDrawOnce } from "./standingtimeline.build";
import {
  type DayMark,
  dayPlaces,
  dayScale,
  hourLabelsShown,
  hourTicks,
  onTheClock,
  spentBy,
  touchReach,
} from "./standingtimeline.dayscale";
import { groupMarks, pct, type TimelineRange } from "./standingtimeline.layout";
import { cappedRows, LaneKey, MarkChip } from "./standingtimeline.marks";
import {
  type MeasureCaption,
  useMeasureCaption,
} from "./standingtimeline.measure";
import { useWidth, Wave } from "./standingtimeline.stage";
import "./standingtimeline.scales.css";

export type DayLineProps = Readonly<{
  scale: "day";
  items: readonly DayMark[];
  // The plan's calendar day in `record`.
  day: string;
  // The clock the caller judged its items late by, so the now-line agrees.
  now: number;
  record: string;
  label: string;
  empty?: string;
  pending?: boolean;
  /** Two thirds of the height, its key left to a screen reader: a strip a reader opens many times a day. */
  compact?: boolean;
}>;

const NARROW_PX = 480;
// A finger's press target; neighbours closer than this split the gap.
const TOUCH_PX = 44;
// Nothing on today's plan holds back from now: its future is drawn too.
const NO_NOW_CLEARANCE = Number.POSITIVE_INFINITY;

const DAY_LANE = {
  theirs: "standing.day.theirs",
  ours: "standing.day.ours",
} as const;

export function DayLine(props: DayLineProps) {
  if (props.pending) {
    return <DayWait label={props.label} compact={props.compact} />;
  }
  if (props.items.length === 0) {
    return (
      <DayShell label={props.label} compact={props.compact}>
        {props.empty && <p className="standing-timeline-note">{props.empty}</p>}
      </DayShell>
    );
  }
  return <DayPlan {...props} />;
}

function DayShell({
  label,
  busy,
  compact,
  shell,
  children,
}: Readonly<{
  label: string;
  busy?: boolean;
  compact?: boolean;
  shell?: RefObject<HTMLDivElement | null>;
  children: ReactNode;
}>) {
  return (
    // biome-ignore lint/a11y/useSemanticElements: a fieldset is a form's group; this one names a drawn line and its controls
    <div
      ref={shell}
      className="standing-timeline"
      data-scale="day"
      role="group"
      aria-label={label}
      aria-busy={busy || undefined}
      data-pending={busy ? "" : undefined}
      data-compact={compact ? "" : undefined}
    >
      {children}
    </div>
  );
}

function DayKey() {
  const t = useT();
  return (
    <div className="standing-timeline-head">
      <LaneKey
        entries={[
          { lane: "theirs", name: t(DAY_LANE.theirs), glyph: "meeting" },
          { lane: "ours", name: t(DAY_LANE.ours), glyph: "task" },
        ]}
      />
    </div>
  );
}

// The key and the stage the plan will stand in, so its arrival moves nothing.
function DayWait({
  label,
  compact,
}: Readonly<{ label: string; compact?: boolean }>) {
  const shell = useRef<HTMLDivElement>(null);
  const sheen = useRef<HTMLSpanElement>(null);
  useBonesSheen(shell, sheen);
  return (
    <DayShell label={label} busy compact={compact} shell={shell}>
      <DayKey />
      <div className="standing-timeline-frame">
        <div className="standing-timeline-stage">
          <TimelineStageBones />
        </div>
      </div>
      <span ref={sheen} className="focus-bones-sheen" aria-hidden="true" />
    </DayShell>
  );
}

function DayPlan({ items, day, now, record, label, compact }: DayLineProps) {
  const frame = useRef<HTMLDivElement>(null);
  const stage = useRef<HTMLDivElement>(null);
  const framePx = useWidth(frame);
  const canvasPx = useWidth(stage);
  const measured = framePx !== null && canvasPx !== null;
  const measure = useMeasureCaption(stage, measured);
  useDrawOnce(frame, measured);
  // A phone's hours come from the frame's width, so nothing is placed before it is read.
  const range = measured
    ? dayScale(day, now, record, items.filter(onTheClock), framePx < NARROW_PX)
    : undefined;
  const places = range && dayPlaces(items, range);
  const pxOf = (item: DayMark) =>
    range && canvasPx ? (pct(Date.parse(item.at), range) / 100) * canvasPx : 0;
  return (
    <DayShell label={label} compact={compact}>
      <DayKey />
      <div
        ref={frame}
        className="standing-timeline-frame standing-timeline-row"
      >
        {places && (
          <DayEdge
            stacks={[
              ["late", places.late],
              ["earlier", places.earlier],
            ]}
          />
        )}
        <div ref={stage} className="standing-timeline-stage">
          {range && places && canvasPx !== null && (
            <>
              <Wave
                points={places.drawn.map((item) => ({
                  side: item.side,
                  px: pxOf(item),
                }))}
                canvasPx={canvasPx}
                endPx={canvasPx}
              />
              <DayCanvas
                range={range}
                zone={record}
                now={now}
                canvasPx={canvasPx}
                measure={measure}
              />
              <DayChips
                timed={places.drawn}
                pxOf={pxOf}
                canvasPx={canvasPx}
                now={now}
              />
            </>
          )}
        </div>
        {places && (
          <DayEdge
            stacks={[
              ["later", places.later],
              ["any", places.anyTime],
            ]}
          />
        )}
      </div>
    </DayShell>
  );
}

const EDGE_WORD = {
  late: "standing.day.late",
  earlier: "standing.day.earlier",
  later: "standing.day.later",
  any: "standing.day.anyTime",
} as const;

type EdgeTone = keyof typeof EDGE_WORD;

function DayEdge({
  stacks,
}: Readonly<{
  stacks: readonly (readonly [EdgeTone, readonly DayMark[]])[];
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const shown = stacks.filter(([, members]) => members.length > 0);
  if (shown.length === 0) {
    return null;
  }
  return (
    <div className="standing-timeline-edge">
      {shown.map(([tone, members]) => (
        <EdgeStack
          key={tone}
          tone={tone}
          members={members}
          text={plural(EDGE_WORD[tone], members.length, {
            count: formatNumber(members.length, locale),
          })}
        />
      ))}
    </div>
  );
}

// Time order, so Tab walks the day as it reads.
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
    const groups = groupMarks(
      onLane.map((item) => (pxOf(item) / canvasPx) * 100),
      canvasPx,
      NO_NOW_CLEARANCE,
    );
    const pxs = groups.map((group) => group.px);
    return groups.map((group, index) => ({
      lane,
      px: group.px,
      reach: touchReach(pxs, index, canvasPx, TOUCH_PX),
      members: group.members.flatMap((at) => onLane[at] ?? []),
    }));
  });
  return (
    <div className="standing-timeline-marks">
      {chips
        .sort((a, b) => a.px - b.px)
        .map(({ lane, px, reach, members }) => (
          <MarkChip
            key={members[0]?.key}
            lane={lane}
            px={px}
            reach={reach}
            members={members}
            spent={spentBy(members, now)}
            laneName={t(DAY_LANE[lane])}
          />
        ))}
    </div>
  );
}

function EdgeStack({
  tone,
  text,
  members,
}: Readonly<{
  tone: EdgeTone;
  text: string;
  members: readonly DayMark[];
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const { ref, props, panel, open } = usePeek<HTMLButtonElement>({
    content: {
      head: text,
      ...cappedRows(
        members,
        (): HTMLElement | null => ref.current,
        (rest) =>
          plural("standing.day.more", rest, {
            count: formatNumber(rest, locale),
          }),
      ),
    },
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

// Drawn for the eye: the chips beside it are the controls.
function DayCanvas({
  range,
  zone,
  now,
  canvasPx,
  measure,
}: Readonly<{
  range: TimelineRange;
  zone: string;
  now: number;
  canvasPx: number;
  measure: MeasureCaption;
}>) {
  const { locale } = useLocale();
  const nowPct = pct(now, range);
  const nowWord = formatTimeOfDay(new Date(now).toISOString(), locale, zone);
  const nowWidth = measure(nowWord, true);
  const nowLeft = within(
    (nowPct / 100) * canvasPx - nowWidth / 2,
    nowWidth,
    canvasPx,
  );
  const ticks = hourTicks(range, zone);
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
          <Fragment key={tick.at}>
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
