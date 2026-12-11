// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useLayoutEffect, useState } from "react";
import { onFontsLoaded } from "../../design-system/fontsloaded";

/** What a meeting's pill shows: time, name and badge; time and badge; time. */
export type Face = "named" | "timed" | "bare";
export const FACES: readonly Face[] = ["named", "timed", "bare"];
export type FaceWidths = Readonly<Record<Face, number>>;
export type PillSlot = Readonly<{
  face: Face;
  opensLeft: boolean;
  lane: number;
}>;

// Room between two pills on one row. It also covers each pill's shift off its
// dot (brief.horizon.css), which differs by a pill's side.
const ROW_GAP = 32;

/** The richest face that fits between the line's ends, and which way it opens. */
function fitting(
  x: number,
  widths: FaceWidths,
  width: number,
): Readonly<{ face: Face; from: number; opensLeft: boolean }> {
  for (const face of FACES) {
    const reach = widths[face];
    if (x + reach <= width) return { face, from: x, opensLeft: false };
    if (x - reach >= 0) return { face, from: x - reach, opensLeft: true };
  }
  // Not even the time fits on either side: it takes the side with more room.
  const opensLeft = x > width - x;
  return { face: "bare", from: opensLeft ? x - widths.bare : x, opensLeft };
}

/**
 * Each meeting's face, side and row, by its place on a line `width` pixels
 * wide. A pill never reaches past either end of the line, so it stays inside
 * the card, and a row holds pills only where they do not touch.
 */
export function placePills(
  pills: readonly Readonly<{ x: number; widths: FaceWidths }>[],
  width: number,
): PillSlot[] {
  const rowEnds: number[] = [];
  return pills.map(({ x, widths }) => {
    const { face, from, opensLeft } = fitting(x, widths, width);
    const free = rowEnds.findIndex((end) => end + ROW_GAP <= from);
    const lane = free >= 0 ? free : rowEnds.length;
    rowEnds[lane] = from + widths[face];
    return { face, opensLeft, lane };
  });
}

type Sized = Readonly<{ key: string; widths: ReadonlyMap<string, FaceWidths> }>;

function faceOf(raw: string | undefined): Face | undefined {
  return FACES.find((face) => face === raw);
}

/**
 * Every pill's width in each face, and the line's width. The line draws all
 * three faces once before paint, measures them, and measures again when its
 * meetings or fonts change; null until then.
 */
export function usePillWidths(track: HTMLElement | null, key: string) {
  const [sized, setSized] = useState<Sized | null>(null);
  const [width, setWidth] = useState(0);
  const widths = sized?.key === key ? sized.widths : null;
  useLayoutEffect(() => {
    if (widths || !track) return;
    const measured = new Map<string, FaceWidths>();
    for (const pill of track.querySelectorAll<HTMLElement>("[data-face]")) {
      const id = pill.dataset.meeting;
      const face = faceOf(pill.dataset.face);
      if (!id || !face) continue;
      const known = measured.get(id) ?? { named: 0, timed: 0, bare: 0 };
      measured.set(id, {
        ...known,
        [face]: pill.getBoundingClientRect().width,
      });
    }
    setWidth(track.clientWidth);
    setSized({ key, widths: measured });
  }, [widths, key, track]);
  useEffect(() => {
    if (!track) return;
    const line = track;
    const resized =
      typeof ResizeObserver === "undefined"
        ? null
        : new ResizeObserver(() => setWidth(line.clientWidth));
    resized?.observe(line);
    const stopFonts = onFontsLoaded(() => setSized(null));
    return () => {
      resized?.disconnect();
      stopFonts();
    };
  }, [track]);
  return widths && { widths, width };
}
