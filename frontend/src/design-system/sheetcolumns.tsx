// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { CSSProperties, ReactNode } from "react";
import "./sheetcolumns.css";

/** One block of a column, and its place in the single column of a phone. */
export type SheetPiece = Readonly<{
  key: string;
  phoneOrder: number;
  node: ReactNode;
}>;

type PieceStyle = CSSProperties & Readonly<{ "--sheet-phone-order": number }>;

/** The columns of a front page. One column interleaves pieces from all three,
 *  so each piece carries its own place in the phone order. */
export function SheetColumns({
  left = [],
  centre,
  right = [],
}: Readonly<{
  left?: readonly SheetPiece[];
  centre: readonly SheetPiece[];
  right?: readonly SheetPiece[];
}>) {
  const sides = [left, right].filter((pieces) => pieces.length > 0).length;
  return (
    <div className="sheet-columns-frame">
      <div className="sheet-columns" data-sides={sides}>
        <Column name="centre" pieces={centre} />
        <Column name="left" pieces={left} />
        <Column name="right" pieces={right} />
      </div>
    </div>
  );
}

function Column({
  name,
  pieces,
}: Readonly<{
  name: "left" | "centre" | "right";
  pieces: readonly SheetPiece[];
}>) {
  if (pieces.length === 0) return null;
  return (
    <div className="sheet-column" data-column={name}>
      {pieces.map((piece) => {
        const style: PieceStyle = { "--sheet-phone-order": piece.phoneOrder };
        return (
          <div key={piece.key} className="sheet-piece" style={style}>
            {piece.node}
          </div>
        );
      })}
    </div>
  );
}
