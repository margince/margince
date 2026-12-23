import { ChevronLeft } from "lucide-react";
import {
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";
import { useAnchoredToTrigger } from "./anchored";
import {
  coveredByDialog,
  focusableWithin,
  panelsOpenedFrom,
  pressedOnToast,
} from "./dialogfocus";

export function Menu({
  open,
  head,
  align = "left",
  anchored,
  children,
}: Readonly<{
  open: boolean;
  head: string;
  align?: "left" | "right";
  /**
   * A panel portalled out of the list and fixed beside its trigger, with the
   * place `useAnchoredToTrigger` gave it, its box and its keys.
   */
  anchored?: Readonly<{
    at: { top: number; left: number; maxHeight: number };
    holdPanel: (node: HTMLFieldSetElement | null) => void;
    onKeyDown: (event: ReactKeyboardEvent<HTMLFieldSetElement>) => void;
  }>;
  children: ReactNode;
}>) {
  return (
    // A fieldset because that is what this is: a set of controls that belong
    // together. Named with it, so both a screen reader and a test can say
    // which menu (and which step of it) they are in.
    <fieldset
      className={`lt-menu${open ? " open" : ""}${align === "right" ? " right" : ""}${anchored ? " anchored" : ""}`}
      // A closed menu leaves the tab order entirely; otherwise Tab walks every
      // option of every filter before reaching the body below it.
      inert={!open}
      aria-label={head}
      ref={anchored?.holdPanel}
      onKeyDown={anchored?.onKeyDown}
      style={
        anchored && {
          top: `${anchored.at.top}px`,
          left: `${anchored.at.left}px`,
          // The anatomy's own ceiling, or less where the window has less room.
          maxHeight: `min(var(--menuMaxBlockSize, 400px), ${anchored.at.maxHeight}px)`,
        }
      }
    >
      <MenuHead head={head} />
      {children}
    </fieldset>
  );
}

/**
 * A `Menu` portalled out of the list and fixed beside its segment, so neither
 * the content column's clipping nor the navigation beside it can cover it.
 * `holdTrigger` goes on the box that holds the segment's trigger. The panel is
 * drawn at the end of its layer, so Tab is carried across by hand. It goes from
 * the trigger into the panel, and from the panel's edge stops back out.
 */
export function useAnchoredMenu(open: boolean, align: "left" | "right") {
  const wrap = useRef<HTMLElement | null>(null);
  const panel = useRef<HTMLFieldSetElement | null>(null);
  const [layer, setLayer] = useState<HTMLElement | null>(null);
  // Inside a dialog the panel joins the dialog's overlay, as OverflowMenu's.
  const holdTrigger = useCallback((node: HTMLElement | null) => {
    wrap.current = node;
    if (node) {
      setLayer(node.closest<HTMLElement>(".overlay") ?? document.body);
    }
  }, []);
  // Callbacks rather than the ref objects, so a render that passes them on
  // never reads a ref.
  const holdPanel = useCallback((node: HTMLFieldSetElement | null) => {
    panel.current = node;
  }, []);
  const at = useAnchoredToTrigger(
    open,
    wrap,
    panel,
    align === "right" ? "end" : "start",
  );
  useEffect(() => {
    const trigger = wrap.current?.querySelector("button");
    if (!open || !trigger) {
      return;
    }
    const intoPanel = (event: KeyboardEvent) => {
      const first = panel.current && focusableWithin(panel.current)[0];
      if (event.key === "Tab" && !event.shiftKey && first) {
        event.preventDefault();
        first.focus();
      }
    };
    trigger.addEventListener("keydown", intoPanel);
    return () => trigger.removeEventListener("keydown", intoPanel);
  }, [open]);
  const onKeyDown = (event: ReactKeyboardEvent<HTMLFieldSetElement>) => {
    const trigger = wrap.current?.querySelector("button");
    if (event.key !== "Tab" || !trigger) {
      return;
    }
    const stops = focusableWithin(event.currentTarget);
    const backward = event.shiftKey;
    if (!isEdgeStop(stops, document.activeElement, backward)) {
      return;
    }
    if (backward) {
      event.preventDefault();
    }
    // Forward is not prevented: from the trigger, Tab goes on to the next control.
    trigger.focus();
  };
  return { holdTrigger, layer, anchored: { at, holdPanel, onKeyDown } };
}

// Whether Tab (or Shift+Tab, `backward`) leaves the panel from `active`. Tab
// takes a radio group as one stop, so only its own group's radios may lie
// beyond a radio on that side.
function isEdgeStop(
  stops: HTMLElement[],
  active: Element | null,
  backward: boolean,
): boolean {
  const index = active instanceof HTMLElement ? stops.indexOf(active) : -1;
  if (index < 0) {
    return false;
  }
  const group =
    active instanceof HTMLInputElement && active.type === "radio"
      ? active.name
      : null;
  const beyond = backward ? stops.slice(0, index) : stops.slice(index + 1);
  return beyond.every(
    (stop) =>
      group !== null &&
      stop instanceof HTMLInputElement &&
      stop.type === "radio" &&
      stop.name === group,
  );
}

/** What a menu or a step of the View panel asks, or the way back from it. */
export function MenuHead({
  head,
  back,
}: Readonly<{
  head: string;
  /** The level above. The face stays the step's name; the label, a clause
   * after it ("back to all filters"), says "back" to one who cannot see the arrow. */
  back?: { label: string; onBack: () => void };
}>) {
  if (!back) {
    return <div className="lt-mhead">{head}</div>;
  }
  return (
    <button
      type="button"
      className="lt-mhead lt-mback"
      // Opens on the visible name, so a reader speaking what they see can say
      // "Status" (WCAG 2.5.3); the clause after it says where Back goes.
      aria-label={`${head}, ${back.label}`}
      onClick={back.onBack}
    >
      <ChevronLeft className="lt-caret" strokeWidth={1.8} aria-hidden="true" />
      {head}
    </button>
  );
}

/**
 * Escape closes the open popup and hands focus back to whatever opened it.
 *
 * Without it the only way out of a filter or column menu is a click elsewhere.
 * A reader who tabbed in would land at the top of the document when it
 * closed, not on the control they were standing on.
 *
 * Keyed on which popup is open rather than on whether one is. Moving straight
 * from one trigger to the next never passes through a closed state. A boolean
 * would hold the first trigger and send focus back to the wrong control.
 */
export function useCloseOnEscape(openKey: string | null, close: () => void) {
  const latest = useRef(close);
  latest.current = close;
  // Captured while the menu is open, so the trigger is still the element that
  // had focus before the reader stepped into the popup.
  const opener = useRef<Element | null>(null);
  useEffect(() => {
    if (openKey === null) {
      return;
    }
    opener.current = document.activeElement;
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || coveredByDialog(opener.current)) {
        return;
      }
      latest.current();
      const back = opener.current;
      if (back instanceof HTMLElement && back.isConnected) {
        back.focus();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [openKey]);
}

/**
 * Click anywhere that is not a menu or its trigger, and the menus close.
 *
 * The handler is read through a ref, so the listener is attached once for the
 * life of the surface. It is not torn down and re-added on every render. A
 * document-level listener that churns is a real cost on a page this size.
 */
export function useCloseOnOutsideClick(close: () => void) {
  const latest = useRef(close);
  latest.current = close;
  useEffect(() => {
    const onClick = (event: MouseEvent) => {
      // An event target is not always an element: a click can land on a text
      // node. Only an element can be asked what it sits inside.
      const target = event.target;
      if (!(target instanceof Element)) {
        return;
      }
      // A click that re-rendered the menu leaves its own target detached by the
      // time this listener runs. Picking an attribute does this: it swaps the
      // attribute list for that attribute's values. A detached node has no
      // ancestors to find, yet the click was inside the menu. Treating it as
      // outside closed the menu on the step that should have advanced it.
      if (!target.isConnected || pressedOnToast(target)) {
        return;
      }
      if (
        target.closest(".lt-menu-wrap, .lt-menu, .lt-vpopover") ||
        inViewSheet(target) ||
        [
          ...document.querySelectorAll<HTMLElement>(
            ".lt-vpanel, .lt-menu.open",
          ),
        ].some((menu) =>
          panelsOpenedFrom(menu).some((panel) => panel.contains(target)),
        ) ||
        inPopupOfAMenu(target)
      ) {
        return;
      }
      latest.current();
    };
    document.addEventListener("click", onClick);
    return () => document.removeEventListener("click", onClick);
  }, []);
}

// A press in a calendar modal raised from a menu or the View panel belongs to
// that menu. A modal that holds a list of its own does not.
function inPopupOfAMenu(target: Element): boolean {
  const modal = target.closest('[aria-modal="true"]');
  return (
    modal !== null &&
    modal.querySelector(".lt-menu, .lt-vpanel") === null &&
    document.querySelector(".lt-menu.open, .lt-vpanel") !== null
  );
}

// The View panel's phone sheet is a modal around the panel, and its heading
// and its edges are the panel's too.
function inViewSheet(target: Element): boolean {
  const sheet = target.closest('[aria-modal="true"]');
  return sheet !== null && sheet.querySelector(".lt-vpanel") !== null;
}
