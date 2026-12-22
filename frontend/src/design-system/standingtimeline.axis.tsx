// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { CSSProperties } from "react";
import {
  formatDayMonth,
  formatDayMonthNearYear,
  monthAndYear,
  monthName,
} from "../format/format.dates";
import { UTC_ZONE } from "../format/timezone";
import { type Locale, useLocale, useT } from "../i18n";
import { readingColours } from "./readingtone";
import type { TimelineGap } from "./standingtimeline";
import {
  axisPct,
  BREAK_MARK_AT,
  instant,
  isWeekly,
  isYearly,
  placeStops,
  RIGHT_ALIGN_AFTER,
  STOP_TICK_PX,
  type TimelineAxis,
  tickLabelsShown,
  ticksOf,
} from "./standingtimeline.layout";
import type { MeasureCaption } from "./standingtimeline.measure";
import { STOPS_NAMED, type Stop } from "./standingtimeline.stops";
import {
  type SpineRun,
  type StretchName,
  spineRuns,
  stretchNames,
  type TimelineStretch,
} from "./standingtimeline.stretches";
import { placed } from "./standingtimeline.window";

type Pos = CSSProperties & Record<`--${string}`, string>;

// The axis, drawn for the eye and hidden from assistive technology: every
// marker and chip on it is a control in the layers beside it.
export function Axis({
  axis,
  nowPct,
  gap,
  overdue,
  todayCrowded,
  stretches,
  record,
  canvasPx,
  stops,
  measure,
  anchors,
}: Readonly<{
  axis: TimelineAxis;
  nowPct: number;
  gap?: TimelineGap;
  // The longest-owed slipped date and where its marker stands: from there to
  // today is overdue.
  overdue?: Readonly<{ key: string; pct: number }>;
  todayCrowded: boolean;
  stretches: readonly TimelineStretch[];
  record: string;
  canvasPx: number;
  stops: readonly Stop[];
  measure: MeasureCaption;
  // Where a stop's chip stands, by the stop's key, when that is not its own day.
  anchors: ReadonlyMap<string, number>;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const gapPct = gap
    ? Math.min(axisPct(instant(gap.from), axis), nowPct)
    : nowPct;
  // A silence that began before the range has no day on the line to mark.
  const gapLine =
    gap && instant(gap.from) >= axis.range.start && gapPct < nowPct
      ? gapPct
      : undefined;
  const pctOf = (at: string) => axisPct(instant(at), axis);
  const todayPx = (nowPct / 100) * canvasPx;
  const todayWord = t("co.spine.today");
  const todayWidth = measure(todayWord, true);
  // Today's word is centred on its bar, held inside the canvas at either end.
  const todayLeft = within(todayPx - todayWidth / 2, todayWidth, canvasPx);
  const todayRoom = todayPx - todayLeft + WORD_AIR_PX;
  const lateFrom = overdue && nowPct > overdue.pct ? overdue.pct : undefined;
  // The silence's words and the overdue's stand beside the line that opens
  // their stretch; a silence older than the range names itself at the start.
  const lineOf = (stop: Stop) => {
    if (stop.tone === "gap") {
      return gapLine;
    }
    return stop.tone === "late" && stop.key === overdue?.key
      ? lateFrom
      : undefined;
  };
  const pxOf = (stop: Stop) => {
    const line = lineOf(stop);
    return (
      (line === undefined ? anchors.get(stop.key) : undefined) ??
      ((line ??
        (stop.tone === "gap" ? 0 : axisPct(placed(stop, record), axis))) /
        100) *
        canvasPx
    );
  };
  // A silence that ended keeps its words between its two days while they fit.
  const endPx =
    gap?.to === undefined
      ? todayPx
      : (Math.min(pctOf(gap.to), nowPct) / 100) * canvasPx;
  const named = nameStops(
    stops,
    pxOf,
    (stop) => {
      if (lineOf(stop) === undefined) {
        return undefined;
      }
      return (stop.tone === "gap" ? endPx : todayPx) - WORD_AIR_PX;
    },
    canvasPx,
    measure,
  );
  // A stage a stop already names (a deal's Won) is not named twice.
  const names = stretchNames(
    stretches,
    (at) => (pctOf(at) / 100) * canvasPx,
    todayPx,
    todayRoom,
    { t, locale, record },
    measure,
  ).filter((name) => !named.some(({ lead }) => lead === name.name));
  // A silence is a problem stretch: red when it puts the record at risk,
  // amber otherwise, never the all-clear's green.
  const tone = readingColours(gap?.tone === "danger" ? "danger" : "warning");
  const vars: Pos = {
    "--standing-timeline-gap-mark": tone.mark,
    "--standing-timeline-gap-ink": tone.ink,
  };
  const farLabel =
    axis.far === undefined
      ? undefined
      : monthAndYear(new Date(axis.far), locale, UTC_ZONE);
  const farPx = (BREAK_MARK_AT / 100) * canvasPx;
  return (
    <div className="standing-timeline-canvas" aria-hidden="true" style={vars}>
      {gapLine !== undefined && (
        <span
          className="standing-timeline-gap"
          style={{ left: `${gapLine}%` }}
        />
      )}
      {lateFrom !== undefined && lateFrom !== gapLine && (
        <span
          className="standing-timeline-overdue"
          style={{ left: `${lateFrom}%` }}
        />
      )}
      <Ticks
        axis={axis}
        locale={locale}
        canvasPx={canvasPx}
        today={[todayLeft, todayLeft + todayWidth]}
        names={names}
        measure={measure}
      />
      <Spine
        runs={spineRuns(stretches, pctOf, nowPct, gapPct)}
        staged={stretches.length > 0}
      />
      <span
        className="standing-timeline-spine is-ahead"
        style={{ left: `${nowPct}%` }}
      />
      {farLabel !== undefined && (
        <>
          <span
            className="standing-timeline-break"
            style={{ left: `${BREAK_MARK_AT}%` }}
          />
          <span
            className="standing-timeline-break-label"
            style={{
              left: `${within(farPx - measure(farLabel) / 2, measure(farLabel), canvasPx)}px`,
            }}
          >
            {farLabel}
          </span>
        </>
      )}
      {lateFrom !== undefined && (
        <span
          className="standing-timeline-overdue-run"
          style={{ left: `${lateFrom}%`, width: `${nowPct - lateFrom}%` }}
        />
      )}
      <span
        className="standing-timeline-now"
        data-crowded={todayCrowded || undefined}
        style={{ left: `${nowPct}%` }}
      />
      <span
        className="standing-timeline-today"
        style={{ left: `${todayLeft}px` }}
      >
        {todayWord}
      </span>
      {names.map((name) => (
        <span
          key={name.key}
          className="standing-timeline-stretch-name"
          data-current={name.current}
          style={{ left: `${name.left}px` }}
        >
          {name.text}
        </span>
      ))}
      {named.map(({ stop, lead, rest, left }) => (
        <span
          key={stop.key}
          className="standing-timeline-stop-label"
          data-tone={stop.tone}
          style={{ left: `${left}px` }}
        >
          <span className="standing-timeline-stop-lead">{lead}</span>
          {rest ? ` ${rest}` : null}
        </span>
      ))}
      {named.map(({ stop, left }) => {
        const line = lineOf(stop);
        if (line === undefined) {
          return null;
        }
        const linePx = (line / 100) * canvasPx;
        return (
          <span
            key={`${stop.key}-tick`}
            className="standing-timeline-stop-tick"
            data-tone={stop.tone}
            style={{
              left: `${left > linePx ? linePx : linePx - STOP_TICK_PX + TICK_AIR_PX}px`,
              width: `${STOP_TICK_PX - TICK_AIR_PX}px`,
            }}
          />
        );
      })}
      {named.map(({ stop }) =>
        // A stop beside its line, or a silence older than the range, has no
        // point on the axis to lead to.
        stop.tone === "gap" || lineOf(stop) !== undefined ? null : (
          <span
            key={`${stop.key}-leader`}
            className="standing-timeline-leader"
            data-tone={stop.tone}
            style={{
              left: `${Math.min(Math.max(pxOf(stop), LEADER_END_PX), canvasPx - LEADER_END_PX)}px`,
            }}
          />
        ),
      )}
    </div>
  );
}

// The air a beside label keeps from the end of its tick.
const TICK_AIR_PX = 2;
// A leader runs to its marker's centre, which stays this far inside the canvas.
const LEADER_END_PX = 12;
// The air a word on the foot keeps from Today's word.
const WORD_AIR_PX = 8;

// A label's left edge, held so the whole label stays on the canvas.
function within(left: number, width: number, canvasPx: number): number {
  return Math.min(Math.max(left, 0), Math.max(canvasPx - width, 0));
}

// The stops named in words, at most `STOPS_NAMED`, each in the fullest
// wording that leaves room for the others.
function nameStops(
  stops: readonly Stop[],
  pxOf: (stop: Stop) => number,
  besideOf: (stop: Stop) => number | undefined,
  canvasPx: number,
  measure: MeasureCaption,
): { stop: Stop; lead: string; rest: string; left: number }[] {
  const places = placeStops(
    stops.map((stop) => ({
      px: pxOf(stop),
      widths: stop.wordings.map(
        ([lead, rest]) =>
          measure(lead, true) + (rest ? measure(` ${rest}`) : 0),
      ),
      beside: besideOf(stop),
    })),
    canvasPx,
    STOPS_NAMED,
  );
  return stops.flatMap((stop, index) => {
    const place = places[index];
    const [lead, rest] = (place && stop.wordings[place.wording]) ?? [];
    return place && lead !== undefined
      ? [{ stop, lead, rest: rest ?? "", left: place.left }]
      : [];
  });
}

// The past spine in runs, one per stage. The current stage is in the accent
// and the earlier ones quieter, each dashed where it runs through the silence.
// A line without stages is one run.
function Spine({
  runs,
  staged,
}: Readonly<{ runs: readonly SpineRun[]; staged: boolean }>) {
  return runs.map((run, index) => (
    <span
      key={run.key}
      className="standing-timeline-spine is-past"
      data-current={run.current || !staged}
      data-joined={index > 0 && !run.quiet}
      data-quiet={run.quiet}
      style={{ left: `${run.left}%`, width: `${run.right - run.left}%` }}
    />
  ));
}

// A grid line's words. On a span across New Year, the first line names its year.
// So does each line that opens a year against `prior`, so the dates read in order.
function tickText(
  range: TimelineAxis["range"],
  day: Date,
  prior: Date | undefined,
  locale: Locale,
): string {
  if (isYearly(range)) {
    return String(day.getUTCFullYear());
  }
  const iso = day.toISOString();
  if (isWeekly(range)) {
    return prior
      ? formatDayMonthNearYear(iso, locale, UTC_ZONE, prior)
      : formatDayMonth(iso, locale, UTC_ZONE);
  }
  return prior
    ? monthAndYear(day, locale, UTC_ZONE)
    : monthName(day.getUTCMonth() + 1, locale);
}

// The air a grid line's name keeps from a word beside it on the foot, and
// how far past its date it starts.
const TICK_GAP_PX = 8;
const TICK_INSET_PX = 8;

type TickLabel = Readonly<{
  at: number;
  pct: number;
  text: string;
  namesYear: boolean;
  width: number;
  left: number;
}>;

// The month (or week, or year) names along the foot. A name that would run
// into Today's word or a stage name is left off, and the next name kept says
// the year it opens.
function Ticks({
  axis,
  locale,
  canvasPx,
  today,
  names,
  measure,
}: Readonly<{
  axis: TimelineAxis;
  locale: Locale;
  canvasPx: number;
  // Where Today's word stands on the foot.
  today: readonly [number, number];
  // The stage names on the foot.
  names: readonly StretchName[];
  measure: MeasureCaption;
}>) {
  const taken: (readonly [number, number])[] = [
    today,
    ...names.map((name) => [name.left, name.left + name.width] as const),
  ];
  const clear = (left: number, end: number) =>
    left >= 0 &&
    end <= canvasPx &&
    taken.every(
      ([start, stop]) =>
        end + TICK_GAP_PX <= start || left >= stop + TICK_GAP_PX,
    );
  const ticks: TickLabel[] = [];
  for (const tick of ticksOf(axis.range)) {
    const day = new Date(tick.at);
    const prior = new Date(ticks.at(-1)?.at ?? axis.range.end);
    const namesYear = prior.getUTCFullYear() !== day.getUTCFullYear();
    const text = tickText(
      axis.range,
      day,
      namesYear ? prior : undefined,
      locale,
    );
    const pct = axisPct(tick.at, axis);
    const width = measure(text);
    const at = (pct / 100) * canvasPx;
    const left =
      pct > RIGHT_ALIGN_AFTER ? at - TICK_INSET_PX - width : at + TICK_INSET_PX;
    if (clear(left, left + width)) {
      ticks.push({ at: tick.at, pct, text, namesYear, width, left });
    }
  }
  const shown = tickLabelsShown(
    ticks.map(({ pct, text, namesYear, width }) => ({
      pct,
      chars: text.length,
      width,
      namesYear,
    })),
    canvasPx,
  );
  return ticks.map((tick, index) =>
    shown[index] ? (
      <span
        key={tick.at}
        className="standing-timeline-tick-label"
        style={{ left: `${tick.left}px` }}
      >
        {tick.text}
      </span>
    ) : null,
  );
}
