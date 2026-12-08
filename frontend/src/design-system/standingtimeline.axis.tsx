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
  stopWidthPx,
  type TimelineAxis,
  tickLabelsShown,
  ticksOf,
} from "./standingtimeline.layout";
import { STOPS_NAMED, type Stop } from "./standingtimeline.stops";
import {
  type SpineRun,
  type StretchName,
  spineRuns,
  stretchNames,
  type TimelineStretch,
} from "./standingtimeline.stretches";

type Pos = CSSProperties & Record<`--${string}`, string>;

// The axis, drawn for the eye and hidden from assistive technology: every
// marker and chip on it is a control in the layers beside it.
export function Axis({
  axis,
  nowPct,
  gap,
  stretches,
  record,
  canvasPx,
  stops,
}: Readonly<{
  axis: TimelineAxis;
  nowPct: number;
  gap?: TimelineGap;
  stretches: readonly TimelineStretch[];
  record: string;
  canvasPx: number;
  stops: readonly Stop[];
}>) {
  const t = useT();
  const { locale } = useLocale();
  const gapPct = gap
    ? Math.min(axisPct(instant(gap.from), axis), nowPct)
    : nowPct;
  // A short silence still reads as a band, so it is never under a chip's width.
  const bandPct = Math.max(
    0,
    Math.min(gapPct, nowPct - (GAP_MIN_PX / canvasPx) * 100),
  );
  const pctOf = (at: string) => axisPct(instant(at), axis);
  const todayPx = (nowPct / 100) * canvasPx;
  const names = stretchNames(
    stretches,
    (at) => (pctOf(at) / 100) * canvasPx,
    todayPx,
    TODAY_WORD_PX,
    { t, locale, record },
  );
  const tone = readingColours(
    gap?.tone && gap.tone !== "neutral" ? gap.tone : "warning",
  );
  const vars: Pos = {
    "--standing-timeline-gap-mark": tone.mark,
    "--standing-timeline-gap-ink": tone.ink,
  };
  // The silence's words stand over the middle of its band.
  const pxOf = (stop: Stop) =>
    ((stop.tone === "gap" ? (bandPct + nowPct) / 2 : pctOf(stop.at)) / 100) *
    canvasPx;
  const named = nameStops(stops, pxOf, canvasPx);
  return (
    <div className="standing-timeline-canvas" aria-hidden="true" style={vars}>
      {gap && nowPct > bandPct && (
        <span
          className="standing-timeline-gap"
          style={{ left: `${bandPct}%`, width: `${nowPct - bandPct}%` }}
        />
      )}
      <Ticks
        axis={axis}
        locale={locale}
        canvasPx={canvasPx}
        nowPct={nowPct}
        names={names}
      />
      <Spine
        runs={spineRuns(stretches, pctOf, nowPct, gapPct)}
        staged={stretches.length > 0}
      />
      <span
        className="standing-timeline-spine is-ahead"
        style={{ left: `${nowPct}%` }}
      />
      {axis.far !== undefined && (
        <span
          className="standing-timeline-break"
          style={{ left: `${BREAK_MARK_AT}%` }}
        >
          <span className="standing-timeline-break-label">
            {monthAndYear(new Date(axis.far), locale, UTC_ZONE)}
          </span>
        </span>
      )}
      <span className="standing-timeline-now" style={{ left: `${nowPct}%` }} />
      <span className="standing-timeline-today" style={{ left: `${nowPct}%` }}>
        {t("co.spine.today")}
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
    </div>
  );
}

// The least width the silence's band is drawn at.
const GAP_MIN_PX = 24;

// The stops named in words, at most `STOPS_NAMED`, each in the fullest
// wording that leaves room for the others.
function nameStops(
  stops: readonly Stop[],
  pxOf: (stop: Stop) => number,
  canvasPx: number,
): { stop: Stop; lead: string; rest: string; left: number }[] {
  const places = placeStops(
    stops.map((stop) => ({
      px: pxOf(stop),
      widths: stop.wordings.map(([lead, rest]) =>
        stopWidthPx(lead.length + (rest ? rest.length + 1 : 0)),
      ),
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

// The past spine in runs, one per stage: the stage the record stands in in the
// accent, the earlier ones quieter, each dashed where it runs through the
// silence. A line without stages is one run.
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

// The room Today's word takes either side of its bar on the bottom row, which
// a grid line's name gives way to.
const TODAY_WORD_PX = 32;
// The air a grid line's name keeps from a stage name beside it.
const TICK_GAP_PX = 8;

function Ticks({
  axis,
  locale,
  canvasPx,
  nowPct,
  names,
}: Readonly<{
  axis: TimelineAxis;
  locale: Locale;
  canvasPx: number;
  nowPct: number;
  // The stage names on the foot, which a grid line's name gives way to.
  names: readonly StretchName[];
}>) {
  const ticks = ticksOf(axis.range).map((tick, index, all) => {
    const day = new Date(tick.at);
    const prior = new Date(all[index - 1]?.at ?? axis.range.end);
    const namesYear = prior.getUTCFullYear() !== day.getUTCFullYear();
    const text = tickText(
      axis.range,
      day,
      namesYear ? prior : undefined,
      locale,
    );
    return { ...tick, pct: axisPct(tick.at, axis), text, namesYear };
  });
  const shown = tickLabelsShown(
    ticks.map(({ pct, text, namesYear }) => ({
      pct,
      chars: text.length,
      namesYear,
    })),
    canvasPx,
  );
  const todayPx = (nowPct / 100) * canvasPx;
  const clearOfToday = (pct: number, chars: number) => {
    const at = (pct / 100) * canvasPx;
    const [start, end] =
      pct > RIGHT_ALIGN_AFTER
        ? [at - 8 - stopWidthPx(chars), at - 8]
        : [at + 8, at + 8 + stopWidthPx(chars)];
    const clearOfNames = names.every(
      (name) =>
        end + TICK_GAP_PX < name.left ||
        start > name.left + name.width + TICK_GAP_PX,
    );
    return (
      clearOfNames &&
      (end < todayPx - TODAY_WORD_PX || start > todayPx + TODAY_WORD_PX)
    );
  };
  return ticks.map((tick, index) => (
    <span
      key={tick.at}
      className={
        tick.pct > RIGHT_ALIGN_AFTER
          ? "standing-timeline-tick hangs-left"
          : "standing-timeline-tick"
      }
      style={{ left: `${tick.pct}%` }}
    >
      {shown[index] && clearOfToday(tick.pct, tick.text.length) && (
        <span className="standing-timeline-tick-label">{tick.text}</span>
      )}
    </span>
  ));
}
