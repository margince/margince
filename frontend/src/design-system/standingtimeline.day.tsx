// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  Fragment,
  type ReactNode,
  type RefObject,
  useRef,
  useState,
} from "react";
import { formatNumber } from "../format/format";
import { formatTimeOfDay, formatWallHour } from "../format/format.dates";
import { useNow } from "../format/now";
import { useLocale, usePlural, useT } from "../i18n";
import { TimelineStageBones, useBonesSheen } from "./focuscard.skeleton";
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
  touchReach,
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
  asOf: string;
  record: string;
  label: string;
  empty?: string;
  pending?: boolean;
}>;

const NARROW_PX = 480;
// A finger's press target; neighbours closer than this split the gap.
const TOUCH_PX = 44;
const MINUTE_MS = 60_000;
// Nothing on today's plan holds back from now: its future is drawn too.
const NO_NOW_CLEARANCE = Number.POSITIVE_INFINITY;

const DAY_LANE = {
  theirs: "standing.day.theirs",
  ours: "standing.day.ours",
} as const;

export function DayLine(props: DayLineProps) {
  if (props.pending) {
    return <DayWait label={props.label} />;
  }
  if (props.items.length === 0) {
    return (
      <DayShell label={props.label}>
        {props.empty && <p className="standing-timeline-note">{props.empty}</p>}
      </DayShell>
    );
  }
  return <DayPlan {...props} />;
}

function DayShell({
  label,
  busy,
  shell,
  children,
}: Readonly<{
  label: string;
  busy?: boolean;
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
function DayWait({ label }: Readonly<{ label: string }>) {
  const shell = useRef<HTMLDivElement>(null);
  const sheen = useRef<HTMLSpanElement>(null);
  useBonesSheen(shell, sheen);
  return (
    <DayShell label={label} busy shell={shell}>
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

function DayPlan({ items, asOf, record, label }: DayLineProps) {
  const plural = usePlural();
  const { locale } = useLocale();
  const frame = useRef<HTMLDivElement>(null);
  const stage = useRef<HTMLDivElement>(null);
  const framePx = useWidth(frame);
  const canvasPx = useWidth(stage);
  const measure = useMeasureCaption(stage, true);
  const now = useMovingNow(asOf);
  const { late, anyTime, timed } = dayPlaces(items);
  const scale = dayScale(now, record, timed, framePx < NARROW_PX);
  const later = timed.filter((item) => Date.parse(item.at) > scale.range.end);
  const drawn = timed.filter((item) => Date.parse(item.at) <= scale.range.end);
  const pxOf = (item: DayMark) =>
    (pct(Date.parse(item.at), scale.range) / 100) * canvasPx;
  const count = (key: EdgeKey, members: readonly DayMark[]) =>
    plural(key, members.length, {
      count: formatNumber(members.length, locale),
    });
  useDrawOnce(frame, true);
  return (
    <DayShell label={label}>
      <DayKey />
      <div
        ref={frame}
        className="standing-timeline-frame standing-timeline-row"
      >
        {late.length > 0 && (
          <div className="standing-timeline-edge">
            <EdgeStack
              tone="late"
              members={late}
              text={count("standing.day.late", late)}
            />
          </div>
        )}
        <div ref={stage} className="standing-timeline-stage">
          <Wave
            points={drawn.map((item) => ({ side: item.side, px: pxOf(item) }))}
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
          <DayChips timed={drawn} pxOf={pxOf} canvasPx={canvasPx} now={now} />
        </div>
        {later.length + anyTime.length > 0 && (
          <div className="standing-timeline-edge">
            {later.length > 0 && (
              <EdgeStack
                tone="later"
                members={later}
                text={count("standing.day.later", later)}
              />
            )}
            {anyTime.length > 0 && (
              <EdgeStack
                tone="any"
                members={anyTime}
                text={count("standing.day.anyTime", anyTime)}
              />
            )}
          </div>
        )}
      </div>
    </DayShell>
  );
}

type EdgeKey =
  | "standing.day.late"
  | "standing.day.later"
  | "standing.day.anyTime";

function useMovingNow(asOf: string): number {
  const tick = useNow(MINUTE_MS);
  const [origin, setOrigin] = useState({ asOf, tick });
  if (origin.asOf !== asOf) {
    setOrigin({ asOf, tick });
  }
  const moved = origin.asOf === asOf ? tick - origin.tick : 0;
  return instant(asOf) + Math.max(moved, 0);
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
  tone: "late" | "later" | "any";
  text: string;
  members: readonly DayMark[];
}>) {
  const { ref, props, panel, open } = usePeek<HTMLButtonElement>({
    content: {
      head: text,
      items: members.map((mark) =>
        markRow(mark, (): HTMLElement | null => ref.current),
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
