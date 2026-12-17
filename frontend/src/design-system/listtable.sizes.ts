// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What each kind of list column asks for in width before any page measures it.
// That is its share, its floor and its cap, and whether it gives way on a narrow page.

/**
 * How the table divides its width when the reader has not resized anything.
 * Sized to its content, a name column with an avatar and a badge takes half
 * the page. So each column takes a share weighted by what it holds.
 *
 * The minimum binds per column, and a header longer than its column wraps
 * between its words. A `share` of null takes its minimum in pixels: a column of translated buttons.
 */
export type ColumnSize = Readonly<{
  share: number | null;
  min: number;
  // For a value whose length hardly changes. The width past it goes to the text
  // columns, or to the trailing gap once only capped columns are left.
  max?: number;
  // Taken from the room past every minimum before any other column grows, so a
  // narrow page spends its spare pixels on what tells rows apart. Columns carrying it split it.
  first?: number;
  // Its first room and its cap stop at the widest value on screen. A page of
  // short values hands the rest to the columns beside it.
  fitsContent?: boolean;
  // Its widest value on screen, up to this, is met before the other columns
  // grow first. So its common short values read whole beside a long name.
  fitsFirst?: number;
  // Once figures are measured, its floor is theirs and its header's, even under
  // `min`. So a column of short counts gives its room to the text beside it.
  floorsMeasured?: boolean;
}>;

// The minimums let the seven default columns of Contacts or Companies, German
// headers included, fit a 1024px window with the rail folded and a scrollbar.
const COLUMN_SIZES = {
  identity: { share: 2.4, min: 180, first: 400 },
  // A deal's title, "Kraftwerk-solutions 22 – Expansion EMEA", read whole.
  longName: { share: 2.4, min: 250, first: 440 },
  numeric: { share: 0.9, min: 110, max: 200, floorsMeasured: true },
  // "28. Sept. 2027" in German, the longest abbreviated date this tree ships.
  date: { share: 0.8, min: 120, max: 150 },
  // A date a warning badge may lead, "Overdue 40 days 7 Nov 2026" in 216px.
  // Squeezed, the badge stays whole: "120 Tage überfällig" takes 148px.
  flaggedDate: {
    share: 0.8,
    min: 150,
    max: 290,
    first: 290,
    fitsContent: true,
    fitsFirst: 220,
  },
  // A row's live signal: "Touched 210 days ago", or a warning badge such as
  // "Antwort 12 Stunden überfällig", 163 to 169px in English and German.
  // It grows beside the name before the name takes all the room it could:
  // "13 Dec · Send the pricing sheet" is read whole.
  signal: {
    share: 1.2,
    min: 140,
    max: 280,
    first: 280,
    fitsContent: true,
    fitsFirst: 180,
  },
  // A company's name, "Zentrum für Robotik Aachen", read whole beside the
  // record's own name before the plain columns grow.
  company: { share: 1.3, min: 120, first: 220 },
  // A 20px avatar beside a full name.
  colleague: { share: 1, min: 150, max: 240 },
  // A score of up to three digits under a one-word header and its sort arrow.
  score: { share: null, min: 80 },
  // The address tells two contacts apart, so it grows beside the name. The
  // standard minimum leaves the German Contacts row room at 1024px.
  email: { share: 1.8, min: 120, first: 240 },
  // A number in international form, "+49 30 12345678", read whole.
  phone: { share: 0.8, min: 160, max: 200 },
  // Two short tags and the "+N" after them, before the strip folds further.
  tags: { share: 1, min: 200, max: 360 },
  standard: { share: 1.3, min: 120 },
  // Two labelled ghost buttons side by side in the longest locale this tree
  // ships: German turns "Edit product" into "Produkt bearbeiten".
  verbs: { share: null, min: 320 },
  // The 32px "…" square inside the cell's 12px padding either side.
  menu: { share: null, min: 56 },
} as const satisfies Readonly<Record<string, ColumnSize>>;

/**
 * A value a column `holds`, where that sets its width. The other kinds follow
 * from a column's flags: `fixed`, `numeric`, `verbs`, or none.
 */
export type ColumnKind = Exclude<
  keyof typeof COLUMN_SIZES,
  "identity" | "numeric" | "standard" | "verbs" | "menu"
>;

/** The column flags that decide a column's size. */
export type SizedColumn = Readonly<{
  key: string;
  fixed?: boolean;
  numeric?: boolean;
  verbs?: boolean | "menu";
  holds?: ColumnKind;
  initiallyHidden?: boolean;
  narrowHidden?: number;
}>;

// A column the list offers rather than draws takes half its kind's share once
// a reader ticks it. So its width comes out of it before the defaults.
const OPTIONAL_SHARE = 0.5;

export function sizeOf(column: SizedColumn): ColumnSize {
  const size = kindSize(column);
  return column.initiallyHidden && size.share !== null
    ? { ...size, share: size.share * OPTIONAL_SHARE }
    : size;
}

function kindSize(column: SizedColumn): ColumnSize {
  if (column.fixed) {
    return column.holds === "longName"
      ? COLUMN_SIZES.longName
      : COLUMN_SIZES.identity;
  }
  if (column.verbs) {
    return column.verbs === "menu" ? COLUMN_SIZES.menu : COLUMN_SIZES.verbs;
  }
  if (column.holds) {
    return COLUMN_SIZES[column.holds];
  }
  return column.numeric ? COLUMN_SIZES.numeric : COLUMN_SIZES.standard;
}

/**
 * The `narrowHidden` columns that start unticked so the shown columns fit
 * `available` at their smallest widths, or at the width a column's short
 * values ask first. So a column goes only where the table would scroll
 * sideways or cut those values, and the name keeps its floor. `choices` are the
 * reader's own ticks: they decide what is shown, and a ticked column stays.
 * Nothing is given up before the box has been measured.
 */
export function crowdedOut(
  columns: readonly SizedColumn[],
  available: number,
  choices: Readonly<Record<string, boolean>> = {},
): readonly string[] {
  const drawn = columns.filter(
    (column) => !(choices[column.key] ?? column.initiallyHidden),
  );
  const room = (column: SizedColumn) => {
    const size = sizeOf(column);
    return Math.max(size.min, size.fitsFirst ?? 0);
  };
  let needed = drawn.reduce((sum, column) => sum + room(column), 0);
  const out: string[] = [];
  for (const column of givingWayOrder(drawn, choices)) {
    if (available <= 0 || needed <= available) {
      break;
    }
    out.push(column.key);
    needed -= room(column);
  }
  return out;
}

function givingWayOrder(
  drawn: readonly SizedColumn[],
  choices: Readonly<Record<string, boolean>>,
): readonly SizedColumn[] {
  const rank = (column: SizedColumn) => column.narrowHidden ?? 0;
  return drawn
    .filter(
      (column) =>
        column.narrowHidden !== undefined && choices[column.key] === undefined,
    )
    .toReversed()
    .toSorted((a, b) => rank(a) - rank(b));
}
