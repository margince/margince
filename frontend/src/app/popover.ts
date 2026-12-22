import { type RefObject, useEffect } from "react";
import { coveredByDialog } from "../design-system/dialogfocus";

/**
 * Dismissal for a popover that owns the document while it is open: Escape from
 * anywhere, or a click outside. The click listener is registered a tick late, so
 * the click that opened the popover does not close it again. Every popover in
 * the chrome uses this one, so they all dismiss the same way.
 */
export function usePopoverDismiss(
  open: boolean,
  panel: RefObject<HTMLElement | null>,
  dismiss: () => void,
): void {
  useEffect(() => {
    if (!open) {
      return;
    }
    const onKey = (event: globalThis.KeyboardEvent) => {
      if (event.key !== "Escape" || coveredByDialog(panel.current)) {
        return;
      }
      // One keystroke closes one layer. An inner layer (the appearance choice)
      // shows itself as a trigger with `aria-expanded` and `aria-controls`.
      // Both are needed: the flag alone also matches the panel's own opener
      // when it lives inside, and Escape would never close that panel.
      if (
        panel.current?.querySelector('[aria-expanded="true"][aria-controls]')
      ) {
        return;
      }
      dismiss();
    };
    // Outside clicks only: a press inside the popover acts on it. A click that
    // should both act and close (a destination) says so at the call site. A
    // dialog raised over the popover answers its own presses, as it does Escape.
    // The row that opened it then stays mounted to show what follows.
    const onClick = (event: globalThis.MouseEvent) => {
      const target = event.target;
      if (target instanceof Node && panel.current?.contains(target)) {
        return;
      }
      // The message, not its region: a press can swap the message before this
      // runs, and a removed one has no region above it.
      if (target instanceof Element && target.closest(".toast")) {
        return;
      }
      const layer =
        target instanceof Element ? target.closest(".overlay") : null;
      if (layer && !layer.contains(panel.current)) {
        return;
      }
      dismiss();
    };
    document.addEventListener("keydown", onKey);
    const timer = window.setTimeout(
      () => document.addEventListener("click", onClick),
      0,
    );
    return () => {
      document.removeEventListener("keydown", onKey);
      window.clearTimeout(timer);
      document.removeEventListener("click", onClick);
    };
  }, [open, panel, dismiss]);
}
