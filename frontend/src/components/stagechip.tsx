// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useState } from "react";
import { ChipFace, chipClass } from "../design-system/chipface";
import { ChevronDown } from "../design-system/icons";
import { Popover } from "../design-system/popover";
import "./stagechip.css";

/**
 * A record's stage in its header, as a chip that opens the ladder: the rungs,
 * the time on each and the moves to the others. Reading where the record
 * stands takes no press; moving it takes one more. `children` gets `close`,
 * so a move that opens its own dialog first puts the panel away.
 */
export function StageChip({
  name,
  word,
  children,
}: Readonly<{
  // What the chip is ("Stage"), said to a screen reader before the word.
  name: string;
  word: string;
  children: (close: () => void) => ReactNode;
}>) {
  const [open, setOpen] = useState(false);
  return (
    <Popover
      dialog
      width="wide"
      open={open}
      onOpenChange={setOpen}
      className={`${chipClass({ "chip-dense": true })} stage-chip`}
      panelClassName="stage-chip-panel"
      label={
        <ChipFace mark={<span className="sr-only">{name}: </span>}>
          {word}
          <ChevronDown aria-hidden="true" className="stage-chip-caret" />
        </ChipFace>
      }
    >
      {children(() => setOpen(false))}
    </Popover>
  );
}
