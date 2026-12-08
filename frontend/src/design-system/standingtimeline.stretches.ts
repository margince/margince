// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatDayMonth } from "../format/format.dates";
import { UTC_ZONE } from "../format/timezone";
import type { Locale, Translator } from "../i18n";
import type { MeasureCaption } from "./standingtimeline.measure";

/** A stretch of the record's life in one stage or phase, from the day it
 *  entered it; it runs until the next stretch begins, the last to today. */
export type TimelineStretch = Readonly<{
  key: string;
  // An ISO instant or date: when the record entered it.
  from: string;
  name: string;
}>;

/** One run of the past spine, as shares of the axis. `current` is the stage
 *  the record stands in; `quiet` runs through the silence before today. */
export type SpineRun = Readonly<{
  key: string;
  left: number;
  right: number;
  current: boolean;
  quiet: boolean;
}>;

/**
 * The past spine from the axis's start to `endPct`, cut where each stretch
 * begins and where the silence does, at `quietPct`. With no stretches it is
 * one run in the current stage's colour.
 */
export function spineRuns(
  stretches: readonly TimelineStretch[],
  pctOf: (at: string) => number,
  endPct: number,
  quietPct = endPct,
): SpineRun[] {
  const starts = stretches.map((stretch) => pctOf(stretch.from));
  const runs = [
    {
      key: "before",
      left: 0,
      right: starts[0] ?? endPct,
      current: stretches.length === 0,
    },
    ...stretches.map((stretch, index) => ({
      key: stretch.key,
      left: starts[index] ?? 0,
      right: starts[index + 1] ?? endPct,
      current: index === stretches.length - 1,
    })),
  ];
  return runs
    .flatMap((run): SpineRun[] => {
      const right = Math.min(run.right, endPct);
      const cut = Math.min(Math.max(quietPct, run.left), right);
      return [
        { ...run, right: cut, quiet: false },
        { ...run, key: `${run.key}-quiet`, left: cut, right, quiet: true },
      ];
    })
    .filter((run) => run.right > run.left);
}

/** A stretch's name on the line's foot: its words, left edge and width. */
export type StretchName = Readonly<{
  key: string;
  // The stretch's own name, which `text` may carry a start day after.
  name: string;
  text: string;
  left: number;
  width: number;
  current: boolean;
}>;

// A name stands this far inside its run, and this far clear of Today's word.
const NAME_INSET_PX = 6;

/**
 * The current stretch's name with the day it began, under its run; a run too
 * short for it carries it hung back from Today, the "since" saying where it
 * begins. The stretch before it is named too when its run has room.
 */
export function stretchNames(
  stretches: readonly TimelineStretch[],
  pxOf: (at: string) => number,
  todayPx: number,
  todayWordPx: number,
  words: Readonly<{ t: Translator; locale: Locale; record: string }>,
  measure: MeasureCaption,
): StretchName[] {
  const current = stretches.at(-1);
  if (!current) {
    return [];
  }
  const start = Math.max(pxOf(current.from), 0);
  const limit = todayPx - todayWordPx;
  const text = words.t("standing.timeline.since", {
    name: current.name,
    date: formatDayMonth(
      current.from,
      words.locale,
      current.from.length === 10 ? UTC_ZONE : words.record,
    ),
  });
  const width = measure(text, true);
  const inside = start + NAME_INSET_PX;
  const left = inside + width <= limit ? inside : limit - width;
  if (left < 0) {
    return [];
  }
  const named: StretchName[] = [
    { key: current.key, name: current.name, text, left, width, current: true },
  ];
  const before = stretches.at(-2);
  if (before) {
    const from = Math.max(pxOf(before.from), 0) + NAME_INSET_PX;
    const room = Math.min(pxOf(current.from), left) - NAME_INSET_PX - from;
    const beforeWidth = measure(before.name);
    if (beforeWidth <= room) {
      named.unshift({
        key: before.key,
        name: before.name,
        text: before.name,
        left: from,
        width: beforeWidth,
        current: false,
      });
    }
  }
  return named;
}
