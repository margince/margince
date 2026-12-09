// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

const DAY_MS = 86_400_000;
const WEEKLY_SPAN_MS = 42 * DAY_MS;
// Past two years a line per month is too dense to name; the axis counts years.
const YEARLY_SPAN_MS = 2 * 366 * DAY_MS;

/** Past this share of the axis a grid line's name hangs to the left of its
 *  line, so the last month's name stays on the canvas. */
export const RIGHT_ALIGN_AFTER = 92;

/** Events closer than this share one marker, its most telling event's: a
 *  marker's press target is 24px wide. */
export const CLUSTER_PX = 24;

/** A mark's chip is this wide with air between neighbours; marks closer than
 *  this share one chip. */
export const MARK_PX = 24;

/** A chip that counts its marks is this much wider than a lone one. */
export const COUNT_PX = 16;

/** The room kept either side of the Today bar, so no chip or its count runs
 *  into it. */
export const TODAY_CLEAR_PX = 28;

// A stop label's width per character at the caption type, and the air kept
// between two stop labels.
const STOP_CHAR_PX = 6.6;
const STOP_GAP_PX = 8;
// How far a label that reads on from its point, or hangs before it, starts
// past the point, so it still sits over it.
const STOP_NUDGE_PX = 8;
/** How far a label beside its point's line sits from it, a tick between. */
export const STOP_TICK_PX = 8;

export type TimelineRange = Readonly<{ start: number; end: number }>;

export type TimelineTick = Readonly<{ at: number; pct: number }>;

/** Milliseconds since the epoch for an ISO date or instant; a date alone is
 *  read as its UTC midnight. */
export function instant(iso: string): number {
  return Date.parse(iso.length === 10 ? `${iso}T00:00:00Z` : iso);
}

/**
 * The span the axis covers. It runs from the first of the month the earliest
 * moment falls in to the last day of the month the latest falls in. The month
 * ticks then start and end the axis. A span under six weeks is cut to whole
 * weeks instead, two at least, since month ticks on one month say nothing.
 */
export function rangeOf(moments: readonly number[]): TimelineRange {
  const start = monthStart(Math.min(...moments));
  const last = Math.max(...moments);
  if (last - start < WEEKLY_SPAN_MS) {
    const weeks = Math.max(
      Math.ceil((last - start + DAY_MS) / (7 * DAY_MS)),
      2,
    );
    return { start, end: start + weeks * 7 * DAY_MS };
  }
  const after = new Date(monthStart(last));
  after.setUTCMonth(after.getUTCMonth() + 1);
  return { start, end: after.getTime() - DAY_MS };
}

/** The least the axis looks ahead of today before a later date is drawn past
 *  a break: a close years out must not shrink this month to a pixel. */
const MIN_LOOKAHEAD_MS = 8 * 7 * DAY_MS;

/** The share of the canvas the dated span takes when a date lies past the
 *  break; the rest holds the break and that date. */
export const BREAK_AT = 86;

/** Where on the canvas the break between the dated span and the far dates
 *  stands. */
export const BREAK_MARK_AT = (BREAK_AT + 100) / 2;

/** The dated span, and the earliest moment past it when any lies so far
 *  ahead that it is drawn past a break at the canvas's right end. */
export type TimelineAxis = Readonly<{ range: TimelineRange; far?: number }>;

/**
 * The axis for a record read at `today`. It looks as far ahead of today as it
 * looks back, at least `MIN_LOOKAHEAD_MS`. It leaves room after today (a week,
 * or a sixth of the time before it), so the Today pill never stands on the
 * axis's end. A date further ahead is not stretched to: it sits past a break.
 * `from` is where the reader's zoom starts the axis, if earlier than every
 * moment.
 */
export function axisOf(
  today: number,
  moments: readonly number[],
  from = today,
): TimelineAxis {
  const first = Math.min(today, from, ...moments);
  const reach = today + Math.max(today - first, MIN_LOOKAHEAD_MS);
  const near = moments.filter((at) => at <= reach);
  const room = Math.max(7 * DAY_MS, (today - first) / 6);
  const range = rangeOf([first, today + room, ...near]);
  const beyond = moments.filter((at) => pastRange(at, range));
  return beyond.length > 0 ? { range, far: Math.min(...beyond) } : { range };
}

// The range ends on its last day's midnight, so an instant later that day is
// still on it.
function pastRange(at: number, range: TimelineRange): boolean {
  return at >= range.end + DAY_MS;
}

/** Where a moment sits on the canvas, as a percentage: on the dated span, or
 *  at the right end past the break. */
export function axisPct(at: number, axis: TimelineAxis): number {
  if (axis.far === undefined) {
    return pct(at, axis.range);
  }
  if (pastRange(at, axis.range)) {
    return 100;
  }
  return Math.round(pct(at, axis.range) * BREAK_AT) / 100;
}

/** Where a moment sits on the axis, as a percentage held to 0–100. */
export function pct(at: number, range: TimelineRange): number {
  const span = range.end - range.start;
  if (span <= 0) {
    return 0;
  }
  const share = ((at - range.start) / span) * 100;
  return Math.round(Math.min(Math.max(share, 0), 100) * 100) / 100;
}

/**
 * The grid lines: every month start inside the range, and every other one past
 * seven months. Past two years, every year start; on a range of weeks, every
 * seventh day.
 */
export function ticksOf(range: TimelineRange): TimelineTick[] {
  const ticks: TimelineTick[] = [];
  if (isWeekly(range)) {
    for (let at = range.start; at <= range.end; at += 7 * DAY_MS) {
      ticks.push({ at, pct: pct(at, range) });
    }
    return ticks;
  }
  if (isYearly(range)) {
    const year = new Date(range.start).getUTCFullYear();
    const first = Date.UTC(year, 0, 1) < range.start ? year + 1 : year;
    for (let year = first; Date.UTC(year, 0, 1) <= range.end; year++) {
      const at = Date.UTC(year, 0, 1);
      ticks.push({ at, pct: pct(at, range) });
    }
    return ticks;
  }
  const step = range.end - range.start > 7 * 31 * DAY_MS ? 2 : 1;
  const cursor = new Date(monthStart(range.start));
  while (cursor.getTime() <= range.end) {
    ticks.push({ at: cursor.getTime(), pct: pct(cursor.getTime(), range) });
    cursor.setUTCMonth(cursor.getUTCMonth() + step);
  }
  return ticks;
}

const TICK_CHAR_PX = 6.4;
// A tick label stands this far from its line.
const TICK_INSET_PX = 8;

/**
 * Which grid-line labels are drawn: a label whose words would run into the
 * one drawn before it is left off, and its line stays. The first label in
 * axis order wins, so the axis's end (which hangs left of its line) is the
 * one that gives way. A label that names its year outranks one that does
 * not, because the labels after it name no year at all.
 */
export function tickLabelsShown(
  ticks: readonly Readonly<{
    pct: number;
    chars: number;
    // The drawn width, where it was measured; else estimated from `chars`.
    width?: number;
    namesYear?: boolean;
  }>[],
  canvasPx: number,
): boolean[] {
  const drawn: { index: number; span: Span; namesYear: boolean }[] = [];
  const runsInto = (span: Span, upTo: number) => {
    const last = drawn[upTo - 1];
    return last !== undefined && span[0] < last.span[1] + TICK_INSET_PX;
  };
  ticks.forEach((tick, index) => {
    const at = (tick.pct / 100) * canvasPx;
    const width = tick.width ?? tick.chars * TICK_CHAR_PX;
    const span: Span =
      tick.pct > RIGHT_ALIGN_AFTER
        ? [at - TICK_INSET_PX - width, at - TICK_INSET_PX]
        : [at + TICK_INSET_PX, at + TICK_INSET_PX + width];
    const namesYear = tick.namesYear === true;
    // The plain labels it would push out go only once the year label fits.
    let kept = drawn.length;
    while (
      namesYear &&
      runsInto(span, kept) &&
      drawn[kept - 1]?.namesYear === false
    ) {
      kept -= 1;
    }
    if (!runsInto(span, kept)) {
      drawn.splice(kept);
      drawn.push({ index, span, namesYear });
    }
  });
  const shown = new Set(drawn.map((label) => label.index));
  return ticks.map((_, index) => shown.has(index));
}

/** Whether the axis counts weeks rather than months. */
export function isWeekly(range: TimelineRange): boolean {
  return range.end - range.start <= WEEKLY_SPAN_MS;
}

/** Whether the axis counts years rather than months. */
export function isYearly(range: TimelineRange): boolean {
  return range.end - range.start > YEARLY_SPAN_MS;
}

/** Which events a reader most needs named, most first. */
const KIND_RANK: Readonly<Record<TimelineKind, number>> = {
  late: 0,
  last: 1,
  ahead: 2,
  end: 3,
  done: 4,
};

export type TimelineKind = "done" | "late" | "last" | "ahead" | "end";

// `decided` marks a deal's won or lost day, which leads any cluster it is in.
export type TimelineItem = Readonly<{
  pct: number;
  kind: TimelineKind;
  decided?: boolean;
}>;

/**
 * Dots that sit closer than `CLUSTER_PX` on a canvas `canvasPx` wide, as one
 * group each, in axis order. `lead` is the member a reader most needs named.
 * That is a deal's outcome first, then an overdue promise, the last contact,
 * the next date ahead, the horizon, and of the rest the latest.
 */
export function clusterEvents(
  items: readonly TimelineItem[],
  canvasPx: number,
): { lead: number; members: number[] }[] {
  const reach = (CLUSTER_PX / canvasPx) * 100;
  const groups: [number, ...number[]][] = [];
  items.forEach((item, index) => {
    const open = groups.at(-1);
    if (open && item.pct - (items[open[0]]?.pct ?? 0) <= reach) {
      open.push(index);
    } else {
      groups.push([index]);
    }
  });
  return groups.map((members) => {
    const [first, ...rest] = members;
    return {
      members,
      lead: rest.reduce(
        (best, index) => (outranks(items, index, best) ? index : best),
        first,
      ),
    };
  });
}

function outranks(
  items: readonly TimelineItem[],
  a: number,
  b: number,
): boolean {
  const decidedA = items[a]?.decided === true;
  if (decidedA !== (items[b]?.decided === true)) {
    return decidedA;
  }
  const kindA = items[a]?.kind ?? "done";
  const kindB = items[b]?.kind ?? "done";
  if (KIND_RANK[kindA] !== KIND_RANK[kindB]) {
    return KIND_RANK[kindA] < KIND_RANK[kindB];
  }
  // Ahead the nearest date matters most, and of slipped ones the longest owed,
  // which opens the overdue stretch; behind, the latest.
  return kindA === "ahead" || kindA === "late" ? a < b : a > b;
}

type Span = readonly [number, number];

/** A stop label's drawn width in pixels for words `chars` long. */
export function stopWidthPx(chars: number): number {
  return chars * STOP_CHAR_PX;
}

/** One stop label to set over the lanes: the point it names, in pixels, and
 *  the widths of its wordings, fullest first. `beside` is set for a point
 *  drawn as a line: the label stands next to it and should end before it. */
export type StopBox = Readonly<{
  px: number;
  widths: readonly number[];
  beside?: number;
}>;

/** Where a stop label went: its left edge and which wording fitted. */
export type StopPlace = Readonly<{ left: number; wording: number }> | null;

/**
 * Sets stop labels given most telling first, at most `limit` of them. Each is
 * centred on its point, or else reads on from it, or else hangs before it, and
 * stays on the canvas, in its fullest wording that touches no other label; a
 * stop with no room is left off rather than cut. A more telling stop never
 * gives up its name or its fullest wording for a less telling one, but it
 * moves off its first place when that lets a later stop be named too.
 */
export function placeStops(
  stops: readonly StopBox[],
  canvasPx: number,
  limit = stops.length,
): StopPlace[] {
  const options = stops.map(({ px, widths, beside }) =>
    [...widths.entries()].flatMap(([wording, width]) =>
      (beside === undefined
        ? [px - width / 2, px - STOP_NUDGE_PX, px - width + STOP_NUDGE_PX].map(
            (wanted) =>
              Math.min(Math.max(wanted, 0), Math.max(canvasPx - width, 0)),
          )
        : besideLefts(px, width, beside, canvasPx)
      ).map((left) => ({ left, wording, span: [left, left + width] as Span })),
    ),
  );
  let best: StopPlace[] = stops.map(() => null);
  let bestRank = -1;
  // Read as a number in base 3, most telling stop highest: named in its
  // fullest wording, named shorter, or left off.
  const rankOf = (places: readonly StopPlace[]) =>
    places.reduce((rank, place) => {
      if (!place) {
        return rank * 3;
      }
      return rank * 3 + (place.wording === 0 ? 2 : 1);
    }, 0);
  const search = (index: number, taken: Span[], places: StopPlace[]) => {
    const named = places.filter(Boolean).length;
    if (index === stops.length || named === limit) {
      const done = [...places, ...stops.slice(index).map(() => null)];
      const rank = rankOf(done);
      if (rank > bestRank) {
        best = done;
        bestRank = rank;
      }
      return;
    }
    for (const option of options[index] ?? []) {
      const [start, end] = option.span;
      const clear = !taken.some((other) =>
        overlaps(other, [start - STOP_GAP_PX, end + STOP_GAP_PX]),
      );
      if (clear) {
        search(
          index + 1,
          [...taken, option.span],
          [...places, { left: option.left, wording: option.wording }],
        );
      }
    }
    search(index + 1, taken, [...places, null]);
  };
  search(0, [], []);
  return best;
}

// A label beside a line reads on from it while it ends before `until`, else
// hangs before it, else reads on past `until`; it never leaves its line.
function besideLefts(
  px: number,
  width: number,
  until: number,
  canvasPx: number,
): number[] {
  const after = px + STOP_TICK_PX;
  const before = px - STOP_TICK_PX - width;
  return [...(after + width <= until ? [after] : []), before, after].filter(
    (left) => left >= 0 && left + width <= canvasPx,
  );
}

function overlaps(a: Span, b: Span): boolean {
  return a[0] < b[1] && b[0] < a[1];
}

function monthStart(at: number): number {
  const day = new Date(at);
  return Date.UTC(day.getUTCFullYear(), day.getUTCMonth(), 1);
}

/** One chip on the mark lane: where it stands and which marks it holds, oldest
 *  first. */
export type MarkGroup = Readonly<{ px: number; members: number[] }>;

/**
 * Where the chips on the mark lane go, for marks given oldest first at `pcts`
 * (shares of the axis) on a canvas `canvasPx` wide with Today at `nowPct`.
 *
 * A chip never reaches past `TODAY_CLEAR_PX` of Today or over the axis's left
 * end. A mark that close to Today is held back to that line rather than drawn
 * under the pill. Marks held to one position, or closer than `MARK_PX` to the
 * group's first mark, share one chip. It stands where its oldest member does.
 * Every gap between two chips is at least `MARK_PX`, and `COUNT_PX` more for
 * each chip that counts: two chips that would touch share one instead.
 */
export function groupMarks(
  pcts: readonly number[],
  canvasPx: number,
  nowPct: number,
): MarkGroup[] {
  const lowest = MARK_PX / 2;
  const highest = Math.max(
    lowest,
    Math.min((nowPct / 100) * canvasPx - TODAY_CLEAR_PX, canvasPx - lowest),
  );
  const room = (group: MarkGroup) =>
    group.members.length > 1 ? COUNT_PX / 2 : 0;
  // A chip that counts is wider, so it stands further in from the left end.
  const inside = (group: { px: number; members: number[] }) => {
    group.px = Math.max(group.px, lowest + room(group));
  };
  const groups: { px: number; members: number[] }[] = [];
  pcts.forEach((share, index) => {
    const px = Math.min(Math.max((share / 100) * canvasPx, lowest), highest);
    const open = groups.at(-1);
    if (open && px - open.px < MARK_PX) {
      open.members.push(index);
      inside(open);
    } else {
      groups.push({ px, members: [index] });
    }
  });
  for (let index = 1; index < groups.length; ) {
    const before = groups[index - 1];
    const after = groups[index];
    if (
      before &&
      after &&
      after.px - before.px < MARK_PX + room(before) + room(after)
    ) {
      before.members.push(...after.members);
      inside(before);
      groups.splice(index, 1);
      index = Math.max(1, index - 1);
    } else {
      index += 1;
    }
  }
  return groups;
}

/**
 * The axis lane's chips moved off the event markers at `blocked`, since a
 * marker keeps its exact day and a chip only stands near its marks. A chip on
 * a marker steps to its left, else its right, and joins the chip before it
 * when neither side is clear.
 */
export function clearOf(
  groups: readonly MarkGroup[],
  blocked: readonly number[],
): MarkGroup[] {
  const half = (members: readonly number[]) =>
    MARK_PX / 2 + (members.length > 1 ? COUNT_PX / 2 : 0);
  const placed: { px: number; members: number[] }[] = [];
  for (const group of groups) {
    const reach = half(group.members);
    const before = placed.at(-1);
    const clear = (px: number) =>
      px >= reach &&
      blocked.every((at) => Math.abs(at - px) >= MARK_PX / 2 + reach) &&
      (!before || px - before.px >= half(before.members) + reach);
    const hit = blocked.find(
      (at) => Math.abs(at - group.px) < MARK_PX / 2 + reach,
    );
    const px =
      hit === undefined
        ? group.px
        : [hit - MARK_PX / 2 - reach, hit + MARK_PX / 2 + reach].find(clear);
    if (px === undefined && before) {
      before.members.push(...group.members);
    } else {
      placed.push({ px: px ?? group.px, members: [...group.members] });
    }
  }
  return placed;
}
