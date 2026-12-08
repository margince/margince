// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** How far back the line looks: a month, a quarter, a year, or back to the
 *  earliest thing the record holds. */
export type TimelineZoom = "month" | "quarter" | "year" | "all";

export const TIMELINE_ZOOMS: readonly TimelineZoom[] = [
  "month",
  "quarter",
  "year",
  "all",
];

const ZOOM_MONTHS: Readonly<Record<Exclude<TimelineZoom, "all">, number>> = {
  month: 1,
  quarter: 3,
  year: 12,
};

/** The instant a zoom starts the axis at, read back from `today`; `all`
 *  starts at the earliest of `moments`. */
export function zoomStart(
  zoom: TimelineZoom,
  today: number,
  moments: readonly number[],
): number {
  if (zoom === "all") {
    return Math.min(today, ...moments);
  }
  const at = new Date(today);
  const month = at.getUTCMonth() - ZOOM_MONTHS[zoom];
  // Held to the month's last day, so 31 March less a month is 28 February.
  const lastDay = new Date(
    Date.UTC(at.getUTCFullYear(), month + 1, 0),
  ).getUTCDate();
  at.setUTCDate(1);
  at.setUTCMonth(month);
  at.setUTCDate(Math.min(new Date(today).getUTCDate(), lastDay));
  return at.getTime();
}

// The zooms a default may open at, narrowest first.
const WIDENING: readonly TimelineZoom[] = ["quarter", "year"];

/**
 * The zoom a line opens at: the narrowest from a quarter up that holds every
 * event the record names, or a month for a young record whose events and
 * logged `marks` all fall inside the last month. With its `whole` history on
 * hand, a record younger than that zoom opens on All time, its own span, so
 * the line is not mostly empty before it began. The default never cuts a
 * named event.
 */
export function defaultZoom(
  today: number,
  events: readonly number[],
  marks: readonly number[] = [],
  whole = false,
): TimelineZoom {
  const earliest = Math.min(today, ...events);
  const first = Math.min(earliest, ...marks);
  const fits = WIDENING.find(
    (zoom) => zoomStart(zoom, today, events) <= earliest,
  );
  if (!fits || (whole && zoomStart(fits, today, []) < first)) {
    return "all";
  }
  const young = zoomStart("month", today, []) <= first;
  return fits === "quarter" && young ? "month" : fits;
}

/**
 * For each zoom whose window (`reach`, any key that tells two windows apart)
 * is one a narrower zoom already shows, that narrower zoom: pressing it would
 * change nothing, so it is offered as the same.
 */
export function sameWindows(
  reach: (zoom: TimelineZoom) => string,
): Partial<Record<TimelineZoom, TimelineZoom>> {
  const same: Partial<Record<TimelineZoom, TimelineZoom>> = {};
  TIMELINE_ZOOMS.forEach((zoom, index) => {
    const narrower = TIMELINE_ZOOMS.slice(0, index).find(
      (other) => !same[other] && reach(other) === reach(zoom),
    );
    if (narrower) {
      same[zoom] = narrower;
    }
  });
  return same;
}
