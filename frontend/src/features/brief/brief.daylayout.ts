// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useCallback, useState, useSyncExternalStore } from "react";
import { onFontsLoaded } from "../../design-system/fontsloaded";

/** What a meeting's pill shows: time, name and badge; time and badge; time. */
export type Face = "named" | "timed" | "bare";
export const FACES: readonly Face[] = ["named", "timed", "bare"];
export type FaceWidths = Readonly<Record<Face, number>>;
type Pill = Readonly<{ x: number; widths: FaceWidths; past: boolean }>;
type Fit = Readonly<{
  face: Face;
  from: number;
  opensLeft: boolean;
  pull: number;
}>;
export type PillSlot = Readonly<{
  face: Face;
  opensLeft: boolean;
  /** How far the pill moves toward the line's start to stay inside it. */
  pull: number;
  lane: number;
  /** Past the rows the line may take, so only its dot is drawn. */
  folded: boolean;
}>;

/** The rows the line takes before further meetings fold into "+N more". */
export const MOST_LANES = 3;

// Room between two pills on one row. It also covers each pill's shift off its
// dot (brief.horizon.css), which differs by a pill's side.
const ROW_GAP = 32;

/** The richest of `faces` that fits between the line's ends, and which way it opens. */
function fitting(
  x: number,
  widths: FaceWidths,
  width: number,
  faces: readonly Face[] = FACES,
): Fit {
  for (const face of faces) {
    const reach = widths[face];
    if (x + reach <= width) return { face, from: x, opensLeft: false, pull: 0 };
    if (x - reach >= 0)
      return { face, from: x - reach, opensLeft: true, pull: 0 };
  }
  // Not even the time fits on either side: it takes the side with more room.
  const opensLeft = x > width - x;
  const from = opensLeft ? x - widths.bare : x;
  return { face: "bare", from, opensLeft, pull: 0 };
}

/**
 * A meeting still to come keeps its name. Where the name fits on neither side
 * of its dot, the pill slides back from the line's end and still covers it.
 */
function named(x: number, widths: FaceWidths, width: number): Fit {
  const reach = widths.named;
  if (reach > width) return fitting(x, widths, width);
  const fit = fitting(x, widths, width, ["named"]);
  if (fit.face === "named") return fit;
  const pull = x + reach - width;
  return { face: "named", from: x - pull, opensLeft: false, pull };
}

type Span = Readonly<{ from: number; to: number }>;

/** The first row, from the top, where `span` touches no pill already placed. */
function freeLane(rows: Span[][], span: Span): number {
  const lane = rows.findIndex((row) =>
    row.every(
      ({ from, to }) => span.to + ROW_GAP <= from || to + ROW_GAP <= span.from,
    ),
  );
  return lane >= 0 ? lane : rows.length;
}

/**
 * Each meeting's face, side and row, by its place on a line `width` pixels
 * wide. A pill never reaches past either end of the line, so it stays inside
 * the card. A row holds pills only where they do not touch. Meetings still to
 * come take their rows first, named. A past one takes the richest face that
 * still has room in a row up to `mostLanes`, latest first. A pill with no row
 * left folds.
 */
export function placePills(
  pills: readonly Pill[],
  width: number,
  mostLanes = Number.POSITIVE_INFINITY,
): PillSlot[] {
  const rows: Span[][] = [];
  const slots = new Map<number, PillSlot>();
  const take = (index: number, fit: Fit, reach: number, lane: number) => {
    rows[lane] = [
      ...(rows[lane] ?? []),
      { from: fit.from, to: fit.from + reach },
    ];
    const { face, opensLeft, pull } = fit;
    slots.set(index, {
      face,
      opensLeft,
      pull,
      lane,
      folded: lane >= mostLanes,
    });
  };
  const ahead = pills.flatMap((pill, index) => (pill.past ? [] : [index]));
  const past = pills.flatMap((pill, index) => (pill.past ? [index] : []));
  for (const index of ahead) {
    const { x, widths } = pills[index] ?? NO_PILL;
    const fit = named(x, widths, width);
    const reach = widths[fit.face];
    take(
      index,
      fit,
      reach,
      freeLane(rows, { from: fit.from, to: fit.from + reach }),
    );
  }
  for (const index of past.reverse()) {
    const { x, widths } = pills[index] ?? NO_PILL;
    const fits = FACES.flatMap((face) => {
      const fit = fitting(x, widths, width, [face]);
      return fit.face === face ? [fit] : [];
    });
    const roomy = fits.find(
      (fit) =>
        freeLane(rows, { from: fit.from, to: fit.from + widths[fit.face] }) <
        mostLanes,
    );
    const fit = roomy ?? fitting(x, widths, width, ["bare"]);
    const reach = widths[fit.face];
    take(
      index,
      fit,
      reach,
      freeLane(rows, { from: fit.from, to: fit.from + reach }),
    );
  }
  return pills.map((_, index) => slots.get(index) ?? FOLDED);
}

const NO_PILL: Pill = {
  x: 0,
  widths: { named: 0, timed: 0, bare: 0 },
  past: true,
};
const FOLDED: PillSlot = {
  face: "bare",
  opensLeft: false,
  pull: 0,
  lane: 0,
  folded: true,
};

type Sized = Readonly<{
  key: string;
  fonts: number;
  widths: ReadonlyMap<string, FaceWidths>;
}>;

function faceOf(raw: string | undefined): Face | undefined {
  return FACES.find((face) => face === raw);
}

/** Every pill's width in each face, as the line draws them now. */
function measurePills(line: HTMLElement): ReadonlyMap<string, FaceWidths> {
  const measured = new Map<string, FaceWidths>();
  for (const pill of line.querySelectorAll<HTMLElement>("[data-face]")) {
    const id = pill.dataset.meeting;
    const face = faceOf(pill.dataset.face);
    if (!id || !face) continue;
    const known = measured.get(id) ?? { named: 0, timed: 0, bare: 0 };
    measured.set(id, { ...known, [face]: pill.getBoundingClientRect().width });
  }
  return measured;
}

/**
 * Every pill's width in each face, and the line's width; null until measured.
 * The line draws all three faces, and `trackRef` measures them as it attaches,
 * which is before paint. A new `key` or a loaded font gives a new ref, so the
 * line draws every face again and is measured again.
 */
export function usePillWidths(key: string) {
  const [sized, setSized] = useState<Sized | null>(null);
  const [width, setWidth] = useState(0);
  const [fonts, setFonts] = useState(0);
  const trackRef = useCallback(
    (line: HTMLElement | null) => {
      if (!line) return;
      setWidth(line.clientWidth);
      setSized({ key, fonts, widths: measurePills(line) });
      const resized =
        typeof ResizeObserver === "undefined"
          ? null
          : new ResizeObserver(() => setWidth(line.clientWidth));
      resized?.observe(line);
      const stopFonts = onFontsLoaded(() => setFonts((loaded) => loaded + 1));
      return () => {
        resized?.disconnect();
        stopFonts();
      };
    },
    [key, fonts],
  );
  const current = sized?.key === key && sized.fonts === fonts;
  return { trackRef, sized: current ? { widths: sized.widths, width } : null };
}

/**
 * Whether the card's stylesheet asks for the list in the line's place. The
 * card's container query sets `--hz-day-form`, so the breakpoint is written
 * once, in brief.horizon.css; it is read again whenever `probe` resizes.
 */
export function useListedByCard(probe: HTMLElement | null): boolean {
  const subscribe = useCallback(
    (changed: () => void) => {
      if (!probe || typeof ResizeObserver === "undefined") return () => {};
      const resized = new ResizeObserver(changed);
      resized.observe(probe);
      return () => resized.disconnect();
    },
    [probe],
  );
  return useSyncExternalStore(
    subscribe,
    () =>
      probe !== null &&
      getComputedStyle(probe).getPropertyValue("--hz-day-form").trim() ===
        "list",
    () => false,
  );
}
