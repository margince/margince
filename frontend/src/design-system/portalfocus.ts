// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// FOCUS, for a panel drawn at the body and read as though it sat by its
// trigger.
//
// Two components portal a panel: the popover and the evidence mark. The portal
// is what lets them work inside a clipping card — a panel opened near the edge
// of `overflow: hidden` loses exactly the part it was opened for — and it is
// also what breaks the one thing a keyboard reader relies on, which is that Tab
// goes where the eye goes.
//
// Both were fixing that by hand, in two copies, and both copies had the same
// two holes. A pointer leaving the trigger closed the panel while a control
// inside it still held focus, so focus fell to `<body>` and the next Tab
// started the page again from the top. And Tab out of the panel walked into
// whatever the body rendered next, not the control that follows the trigger.
//
// So the rule lives once, here: for focus, the panel behaves as though it were
// the trigger's next sibling. It is no focus trap: a reader who tabs past the
// panel leaves it. A toast's controls come first if one is up, because it leaves
// on a timer and is last in the DOM.

import {
  type KeyboardEvent as ReactKeyboardEvent,
  type RefObject,
  useCallback,
  useEffect,
  useRef,
} from "react";
import { toastStops } from "./dialogfocus";
import { focusableStandIn, focusTrigger, inClosedPart } from "./fold";
import { takesPress } from "./pressable";

// What a reader can land on. A CSS selector rather than a rule, but it is read
// by all three behaviours below and a panel whose first stop and last stop were
// found by two different selectors would be a panel that lets go of focus at
// one end and not the other. A natively disabled control is no stop: `focus()`
// on it does nothing. One refused through `aria-disabled` is.
const FOCUSABLE =
  'a[href], button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])';

/**
 * usePortalPanelFocus gives a portalled panel the focus behaviour it would
 * have had as a DOM sibling of its trigger.
 *
 * `openedBy` is the distinction focus turns on. A press is a reader asking for
 * the panel and focus follows them into it; a pointer settling is not, and
 * taking focus off whatever they were doing would be the page grabbing at
 * them — so a hover-opened panel is left alone.
 *
 * Spread the returned props on the panel element.
 */
export function usePortalPanelFocus({
  open,
  openedBy,
  trigger,
  panel,
  landing,
}: Readonly<{
  open: boolean;
  openedBy: "press" | "hover";
  trigger: RefObject<HTMLElement | null>;
  panel: RefObject<HTMLElement | null>;
  // Where a press lands in place of the first stop: the panel's own heading,
  // which takes focus from a script and none from Tab.
  landing?: RefObject<HTMLElement | null>;
}>): {
  onFocus: () => void;
  onKeyDown: (event: ReactKeyboardEvent<HTMLElement>) => void;
} {
  // Whether focus has been INSIDE the panel during this opening. Recorded
  // while it is open, because by the time the close runs the panel is gone and
  // there is nothing left to ask.
  const held = useRef(false);

  // Focus moves into the panel when a press opens it, if there is anything in
  // it to land on. A panel of prose has no stops at all and takes no focus, so
  // the reader stays on the trigger they pressed — a panel of CONTROLS a
  // keyboard reader can see and cannot reach is what this prevents.
  useEffect(() => {
    if (!open || openedBy === "hover") {
      return;
    }
    // On the first control that does something. A panel where every one is
    // refused still takes focus, so the reader reaches the sentences.
    const stops = stopsIn(panel.current);
    (landing?.current ?? stops.find(takesPress) ?? stops[0])?.focus();
  }, [open, openedBy, panel, landing]);

  // The panel closed. If it took focus down with it, hand it back.
  //
  // ONLY where the unmount dropped it on the floor. A control inside the panel
  // may close it and send the reader somewhere on purpose — the receipt's "Full
  // history" opens a drawer and focuses it — and a return that fired there
  // would pull them straight back out of what they just opened. Focus resting
  // on `<body>` is the tell that nobody claimed it.
  useEffect(() => {
    if (open) {
      return;
    }
    if (!held.current) {
      return;
    }
    held.current = false;
    const landed = trigger.current?.ownerDocument.activeElement;
    if (landed === null || landed === trigger.current?.ownerDocument.body) {
      focusTrigger(trigger);
    }
  }, [open, trigger]);

  const onFocus = useCallback(() => {
    held.current = true;
  }, []);

  // TAB, RELATIVE TO THE TRIGGER rather than to the body.
  //
  // Forward off the last stop goes to a toast's controls if one is up, then to
  // whatever follows the trigger on the page. Backward off the first stop goes to
  // the trigger or its stand-in. Every stop between them is the browser's own.
  const onKeyDown = useCallback(
    (event: ReactKeyboardEvent<HTMLElement>) => {
      if (event.key !== "Tab" || insideADialog(trigger.current)) {
        return;
      }
      const stops = stopsIn(panel.current);
      const active = panel.current?.ownerDocument.activeElement ?? null;
      if (event.shiftKey) {
        if (active !== stops[0] && !isLanding(active, landing)) {
          return;
        }
        event.preventDefault();
        focusTrigger(trigger);
        return;
      }
      if (active === stops[stops.length - 1]) {
        tabOutOfPanel(event, trigger, panel);
      }
    },
    [panel, trigger, landing],
  );

  return { onFocus, onKeyDown };
}

function tabOutOfPanel(
  event: ReactKeyboardEvent<HTMLElement>,
  trigger: RefObject<HTMLElement | null>,
  panel: RefObject<HTMLElement | null>,
): void {
  const [firstOnToast] = toastStops();
  if (firstOnToast) {
    event.preventDefault();
    firstOnToast.focus();
    routeTabFromToast(trigger, panel);
    return;
  }
  // With no stop after the trigger, the browser's own Tab runs from it.
  const next = besideTheTrigger(trigger.current, panel.current);
  if (!next) {
    focusTrigger(trigger);
    return;
  }
  event.preventDefault();
  next.focus();
}

// Tab off the toast's ends. It holds until focus leaves the toast, not for the
// panel's life: a panel that shuts on blur still owes the reader their place.
function routeTabFromToast(
  trigger: RefObject<HTMLElement | null>,
  panel: RefObject<HTMLElement | null>,
): void {
  const visit = new AbortController();
  const onKey = (event: KeyboardEvent) => {
    if (event.key !== "Tab") {
      return;
    }
    const onToast = toastStops();
    const from = event.shiftKey ? onToast[0] : onToast.at(-1);
    if (from === undefined || event.target !== from) {
      return;
    }
    const opener = trigger.current && focusableStandIn(trigger.current);
    const next = event.shiftKey
      ? (stopsIn(panel.current).at(-1) ?? opener)
      : besideTheTrigger(trigger.current, panel.current);
    // With no stop left on the page, the browser's own Tab leaves it from here.
    if (!next || onToast.includes(next)) {
      return;
    }
    event.preventDefault();
    next.focus();
  };
  const onFocus = (event: FocusEvent) => {
    if (!toastStops().some((stop) => stop === event.target)) {
      visit.abort();
    }
  };
  document.addEventListener("keydown", onKey, { signal: visit.signal });
  document.addEventListener("focusin", onFocus, { signal: visit.signal });
}

// INSIDE A DIALOG THIS RULE STANDS DOWN.
//
// A dialog owns the Tab key while it is open (dialogfocus.ts), and it already
// knows about this panel: it finds it through the trigger's own `aria-controls`
// and holds Tab inside it, because a reader must not be able to walk out of a
// dialog into the page it is covering. "Where the trigger sits on the page" is
// the wrong question there — the page behind is exactly where Tab may not go.
function insideADialog(trigger: HTMLElement | null): boolean {
  return trigger?.closest('[role="dialog"][aria-modal="true"]') != null;
}

export function stopsIn(panel: HTMLElement | null): HTMLElement[] {
  return panel ? [...panel.querySelectorAll<HTMLElement>(FOCUSABLE)] : [];
}

// The next stop after the trigger IN THE PAGE, which is where Tab would have
// gone had the panel never existed.
//
// The panel's own stops are excluded: it sits at the body, usually after
// everything else, so a walk that counted them would send a reader from the end
// of the panel back into its own beginning.
export function besideTheTrigger(
  trigger: HTMLElement | null,
  panel: HTMLElement | null,
  step: 1 | -1 = 1,
): HTMLElement | null {
  if (!trigger) {
    return null;
  }
  const dialog = trigger.closest<HTMLElement>(
    '[role="dialog"][aria-modal="true"]',
  );
  const root = dialog ?? trigger.ownerDocument.body;
  const from = focusableStandIn(trigger);
  const page = [...root.querySelectorAll<HTMLElement>(FOCUSABLE)].filter(
    (stop) => !panel?.contains(stop) && (stop === from || !inClosedPart(stop)),
  );
  const here = page.indexOf(from);
  // A trigger the walk cannot find is one that is itself unfocusable — a
  // `disabled` attribute arriving with the panel still up. Nothing follows it
  // that this can name, so the browser's own answer stands.
  if (here < 0) {
    return null;
  }
  return (
    page[here + step] ??
    (dialog ? page[step === 1 ? 0 : page.length - 1] : null) ??
    null
  );
}

function isLanding(
  node: Element | null,
  landing: RefObject<HTMLElement | null> | undefined,
): boolean {
  return landing !== undefined && node === landing.current;
}
