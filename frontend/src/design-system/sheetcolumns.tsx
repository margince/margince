// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { CSSProperties, ReactNode } from "react";
import { useMarker } from "./marker";
import "./sheetcolumns.css";

type SheetColumn = "left" | "centre" | "right";

/** One block of a column, and its place in the single column of a phone. */
export type SheetPiece = Readonly<{
  key: string;
  phoneOrder: number;
  node: ReactNode;
}>;

type Placed = SheetPiece & Readonly<{ column: SheetColumn }>;

type Run = Readonly<{ column: SheetColumn; pieces: readonly Placed[] }>;

/** Where a run stands in one layout's grid: its first row, whether it closes its column, whether one stands above it. */
type Place = Readonly<{ row: number; last: boolean; below: boolean }>;

/** Pieces next to each other in one column move as one block, so they never share a row with another column. */
function runsOf(pieces: readonly Placed[]): Run[] {
  const runs: { column: SheetColumn; pieces: Placed[] }[] = [];
  for (const piece of pieces) {
    const run = runs.at(-1);
    if (run?.column === piece.column) run.pieces.push(piece);
    else runs.push({ column: piece.column, pieces: [piece] });
  }
  return runs;
}

/** Each run's row in its lane; a lane is a column of one layout. */
function placeIn(
  runs: readonly Run[],
  laneOf: (column: SheetColumn) => string,
): Readonly<{ places: Place[]; rows: number }> {
  const lanes = runs.map((run) => laneOf(run.column));
  const seen = new Map<string, number>();
  const places = lanes.map((lane, at) => {
    const row = (seen.get(lane) ?? 0) + 1;
    seen.set(lane, row);
    return { row, last: !lanes.slice(at + 1).includes(lane), below: row > 1 };
  });
  return { places, rows: Math.max(1, ...seen.values()) };
}

const FIRST: Place = { row: 1, last: true, below: false };

type RunStyle = CSSProperties &
  Readonly<Record<`--sheet-${"row" | "end" | "above"}-${2 | 3}`, string>>;

function runStyle(two: Place, three: Place): RunStyle {
  return {
    "--sheet-row-2": String(two.row),
    "--sheet-end-2": two.last ? "-1" : "auto",
    "--sheet-above-2": two.below ? "1" : "0",
    "--sheet-row-3": String(three.row),
    "--sheet-end-3": three.last ? "-1" : "auto",
    "--sheet-above-3": three.below ? "1" : "0",
  };
}

/** The columns of a front page. The document holds every piece in the phone's
 *  order at every width, so the keyboard and a screen reader walk the page by
 *  importance; a wide page only places each block in its column. */
export function SheetColumns({
  left = [],
  centre,
  right = [],
  foot,
}: Readonly<{
  left?: readonly SheetPiece[];
  centre: readonly SheetPiece[];
  right?: readonly SheetPiece[];
  /** What closes the page: across the sheet under every column's end. */
  foot?: ReactNode;
}>) {
  const pieces = [
    ...centre.map((piece) => ({ ...piece, column: "centre" as const })),
    ...left.map((piece) => ({ ...piece, column: "left" as const })),
    ...right.map((piece) => ({ ...piece, column: "right" as const })),
  ].sort((a, b) => a.phoneOrder - b.phoneOrder);
  const runs = runsOf(pieces);
  const footMarks = useMarker();
  const sides = new Set(
    pieces.map((piece) => piece.column).filter((column) => column !== "centre"),
  ).size;
  const two = placeIn(runs, (column) =>
    column === "centre" ? "centre" : "side",
  );
  const three = placeIn(runs, (column) => column);
  // The foot takes the row after the closing 1fr, so no run that runs to the end overlaps it.
  const rows: CSSProperties &
    Readonly<Record<`--sheet-${"rows" | "foot"}-${2 | 3}`, string>> = {
    "--sheet-rows-2": String(two.rows),
    "--sheet-rows-3": String(three.rows),
    "--sheet-foot-2": String(two.rows + 2),
    "--sheet-foot-3": String(three.rows + 2),
  };
  return (
    <div className="sheet-columns-frame">
      <div className="sheet-columns" data-sides={sides} style={rows}>
        {runs.map((run, at) => (
          <div
            key={run.pieces[0]?.key}
            className="sheet-run"
            data-column={run.column}
            style={runStyle(two.places[at] ?? FIRST, three.places[at] ?? FIRST)}
          >
            {run.pieces.map((piece) => (
              <div key={piece.key} className="sheet-piece">
                {piece.node}
              </div>
            ))}
          </div>
        ))}
        {foot !== undefined && (
          <div className="sheet-foot marker" ref={footMarks.ref}>
            {foot}
            {footMarks.layers}
          </div>
        )}
      </div>
    </div>
  );
}
