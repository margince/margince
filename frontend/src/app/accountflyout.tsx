// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useCallback, useId, useRef, useState } from "react";
import { ActionGlyph, type ActionKey } from "../design-system/actionicons";
import { ChevronRight } from "../design-system/icons";
import type { RowSeat } from "./accountseats";
import { usePopoverDismiss } from "./popover";

/**
 * A layer that flies out of one row of the account menu. Its dismissal listener
 * registers after the menu's, since it only opens inside an open menu. On
 * Escape the menu's listener sees the expanded row and stands down (app/popover.ts).
 */
export function useFlyout(seat: number, move: (at: number) => void) {
  const [open, setOpen] = useState(false);
  const panel = useRef<HTMLDivElement>(null);
  const id = useId();

  // Focus goes back to the row only when the flyout held it. An outside click
  // has already put focus where the reader wanted it.
  const close = useCallback(() => {
    const held = panel.current?.contains(document.activeElement) ?? false;
    setOpen(false);
    if (held) {
      move(seat);
    }
  }, [seat, move]);

  usePopoverDismiss(open, panel, close);

  return { open, setOpen, panel, id, close };
}

type Flyout = ReturnType<typeof useFlyout>;

/**
 * The row that opens a flyout, and the seat the flyout is positioned against.
 * Click or Enter toggles it and Right opens it.
 */
export function FlyoutRow({
  label,
  action,
  seat,
  flyout,
  popup,
  children,
}: Readonly<{
  label: string;
  /** The row's glyph: every row of the account menu leads with one. */
  action: ActionKey;
  seat: RowSeat;
  flyout: Flyout;
  /** What the flyout is, when it is a widget `aria-haspopup` can name. */
  popup?: "menu";
  children: ReactNode;
}>) {
  return (
    // `role="none"`: a menu's children are its items, and a plain div between
    // the two would break that parentage.
    <div className="acctflyoutseat" role="none">
      <button
        type="button"
        className="acctrow"
        role="menuitem"
        aria-haspopup={popup}
        // The dismissal guard in app/popover.ts reads these two together.
        aria-expanded={flyout.open}
        aria-controls={flyout.open ? flyout.id : undefined}
        {...seat}
        onClick={() => flyout.setOpen((was) => !was)}
        onKeyDown={(event) => {
          if (event.key !== "ArrowRight") {
            return;
          }
          flyout.setOpen(true);
          event.preventDefault();
          event.stopPropagation();
        }}
      >
        <ActionGlyph action={action} />
        <span className="acctrowlabel">{label}</span>
        <ChevronRight size={14} className="acctmore" aria-hidden />
      </button>
      {flyout.open && children}
    </div>
  );
}
