// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useRef, useState } from "react";
import { type FoldEnds, useFocusHandBack, useFold } from "./fold";

// The body's one child is its content, so its height is the open height.
const contentEnds: FoldEnds = (box) => ({
  shut: 0,
  open: box.firstElementChild?.getBoundingClientRect().height ?? 0,
});

/**
 * A quiet toggle and the body it opens in place, moving the body's height on
 * the way. Spread `toggle` on the button and `body` on the box, and draw the
 * box's content only while `shown`: it leaves the page once shut.
 */
export function useFoldBody() {
  const id = useId();
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const shown = useFold(box, open, contentEnds);
  useFocusHandBack(id, open);
  return {
    shown,
    toggle: {
      "aria-expanded": open,
      "aria-controls": id,
      onClick: () => setOpen(!open),
    },
    body: { ref: box, id, hidden: !shown },
  };
}
