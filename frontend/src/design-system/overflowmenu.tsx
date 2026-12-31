import {
  type ComponentPropsWithRef,
  createContext,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  type RefObject,
  useCallback,
  useContext,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";
import { ACTION_ICONS, isActionKey } from "./actionicons";
import { useAnchoredToTrigger } from "./anchored";
import { Button } from "./button";
import { ChipFace, chipClass } from "./chipface";
import {
  coveredByDialog,
  panelsOpenedFrom,
  pressedInLayerAbove,
  useDialogFocus,
  useDialogLayer,
} from "./dialogfocus";
import { verbName } from "./iconaction";
import { type LineIcon, MoreHorizontal } from "./icons";
import { type MenuGlyphs, MenuRows } from "./menurows";
import { useTooltip } from "./tooltip";

// Whether an item sets something rather than doing something (a toggle, or a
// control that draws a region open). That is the one shape of item a menu must
// not close under.
//
// A verb is finished when it has run. A menu still standing over the page
// after it reads as a control that never took the press. A switch is not
// finished: the reader came here to set two of them. The control that opened
// a region is also the only control that closes it again. The button says
// which it is, since `aria-pressed` and `aria-expanded` make that claim. So
// nothing has to be declared at the call site. An item that grows a toggle
// later carries the right behaviour the moment it says so.
function isSetting(item: Element): boolean {
  return (
    item.hasAttribute("aria-pressed") || item.hasAttribute("aria-expanded")
  );
}

// The sentences outside the panel that say why its refused items are refused.
//
// A record page states its refusal once, in its header, and points every
// refused verb at it. In a narrow window that line is cut short, and the open
// panel covers it, so a reader sees greyed rows and no reason. The panel draws
// those sentences itself. A sentence already inside the panel is left alone.
function borrowedReasons(panel: HTMLElement): string[] {
  const reasons = new Set<string>();
  for (const item of panel.querySelectorAll(
    "[aria-describedby]:is(:disabled, [data-refused])",
  )) {
    for (const id of item.getAttribute("aria-describedby")?.split(/\s+/) ??
      []) {
      const sentence = id ? document.getElementById(id) : null;
      const text = sentence?.textContent?.trim();
      if (sentence && text && !panel.contains(sentence)) {
        reasons.add(text);
      }
    }
  }
  return [...reasons];
}

// Up and Down walk the panel's own buttons and links. A refused row is a stop,
// since the panel prints its reason. A field inside keeps its arrows for itself. A dialog an item opened bubbles here through the
// portal, so a key from outside the panel's DOM is not the menu's.
function walkItems(event: ReactKeyboardEvent<HTMLDivElement>) {
  const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
  const here = event.target;
  if (
    step === undefined ||
    !(here instanceof HTMLElement) ||
    !event.currentTarget.contains(here) ||
    !here.matches("button, a")
  ) {
    return;
  }
  const items = [
    ...event.currentTarget.querySelectorAll<HTMLElement>(
      "button:not(:disabled), a[href]",
    ),
  ];
  // Consumed at the ends too, or the page scrolls under an open menu.
  event.preventDefault();
  items[items.indexOf(here) + step]?.focus();
}

// A row's lead: its verb's glyph, or the turning mark in its place. An AI
// verb's variant draws ✦ in place of a glyph.
const LEAD =
  ":scope > .action-glyph, :scope > .busy-mark, :scope > .sparks-mark";

/**
 * Where the rows as drawn break the menu's contract, one sentence each. Read
 * from the DOM, because each row is the caller's own component and decides by
 * its own grants whether it renders at all.
 */
export function menuFaults(panel: HTMLElement, glyphs: MenuGlyphs): string[] {
  const rows = [...panel.querySelectorAll<HTMLElement>(".btn, a[href]")];
  const named = (row: Element) => `"${row.textContent?.trim() ?? ""}"`;
  const faults: string[] = [];
  if (panel.querySelector(".overflow-menu-group")) {
    for (const row of rows.filter(
      (each) => !each.closest(".overflow-menu-group"),
    )) {
      faults.push(
        `${named(row)} sits outside every MenuGroup of a grouped menu`,
      );
    }
  }
  if (glyphs === "none") {
    return faults;
  }
  for (const row of rows.filter((each) => !each.querySelector(LEAD))) {
    faults.push(`${named(row)} has no action= glyph in a menu that draws them`);
  }
  const byGlyph = new Map<LineIcon | string, string>();
  for (const mark of panel.querySelectorAll<SVGElement>(".action-glyph")) {
    const key = mark.getAttribute("data-action") ?? "";
    const glyph = isActionKey(key) ? ACTION_ICONS[key] : key;
    const before = byGlyph.get(glyph);
    if (before !== undefined && before !== key) {
      faults.push(`${before} and ${key} draw one glyph in one menu`);
    }
    byGlyph.set(glyph, key);
  }
  return faults;
}

const CloseMenu = createContext<() => void>(() => undefined);

/** For a pick made in a panel an item opened (a `ListPopover`'s): closes the menu
 *  and focuses its trigger, as choosing an item does. Outside a menu, nothing. */
export function useCloseOverflowMenu(): () => void {
  return useContext(CloseMenu);
}

// OverflowMenu folds the verbs a record offers but a reader rarely wants
// (merge, archive, share) behind one control. The header then carries identity
// and the frequent actions. It avoids a row of buttons of equal weight, where
// the destructive ones sit next to the routine ones.
//
// The children are the caller's own action components, so the menu owns only
// the disclosure. It closes on Escape, on a click outside, and on a chosen item
// that does something rather than sets something (`isSetting`).
//
// The children render once the menu is first opened, because they have reads of
// their own. Then they stay mounted, so a dialog outlives the hidden panel.
//
// The panel is portalled to its layer: the dialog's overlay, or the body. In
// its own container a Panel's hidden overflow clipped it, so a row near a
// card's bottom edge lost its actions. Positioned against the trigger, it
// stays under its button wherever that button has moved to.
export function OverflowMenu({
  label,
  word,
  text,
  face = "pill",
  icon = <MoreHorizontal aria-hidden="true" />,
  inline = false,
  bare = false,
  triggerId,
  align = "end",
  within = null,
  pending = false,
  keepMounted = false,
  glyphs = "none",
  describedBy,
  children,
}: Readonly<{
  label: string;
  /** The id of a sentence about the trigger, such as the refusal of its last write. */
  describedBy?: string;
  /**
   * Whether every row leads with its `action` glyph, or none does. The census
   * rule `overflowmenu-icons` holds every menu to stating it; `none` is for a
   * pick list or a list of places, never for verbs.
   */
  glyphs?: MenuGlyphs;
  /** A trigger that prints its verb after the glyph, as a pill; `label` stays its full name and starts with it. */
  text?: string;
  /** How a `text` trigger is drawn: a `pill` over a picture, or a `button` beside other buttons, its word first. A `chip` sits in a line of chips. */
  face?: "pill" | "button" | "chip";
  /** The write an item started is out: the trigger shows it as `Button pending` does. */
  pending?: boolean;
  /** Where the panel hangs: off the trigger's `end` (a mark at a row's end), its `start`, or its `center`. */
  align?: "start" | "end" | "center";
  /** A box the panel stays inside as well as the window, such as the card from `usePanelEdge`. */
  within?: RefObject<HTMLElement | null> | null;
  /** The trigger's glyph, `aria-hidden`; the three dots unless the menu holds one kind of item (the chats a number opens). */
  icon?: ReactNode;
  /** A trigger inside a line of text, as `IconAction inline`: the square keeps its target and takes one line box. */
  inline?: boolean;
  /** A glyph trigger with no edge at rest, as `IconAction variant="bare"`. */
  bare?: boolean;
  /** The trigger's id, for a `<label>` elsewhere in the row that opens the same menu. */
  triggerId?: string;
  /** A short word the trigger's name starts with, where `label` does not hold it. */
  word?: string;
  /**
   * Mount the children at once, not on the first open. A list's create reads
   * `#/<screen>/new` at mount, so a deferred menu would leave its form shut.
   */
  keepMounted?: boolean;
  children: ReactNode;
}>) {
  const [open, setOpen] = useState(false);
  const [everOpened, setEverOpened] = useState(false);
  const wrap = useRef<HTMLDivElement | null>(null);
  const panel = useRef<HTMLDivElement | null>(null);
  const panelId = useId();
  const {
    ref: triggerRef,
    trigger: tipTrigger,
    tip,
  } = useTooltip<HTMLButtonElement>(label);
  const at = useAnchoredToTrigger(open, triggerRef, panel, align, within);
  const { layer, joinLayer, join } = useDialogLayer(wrap, keepMounted);
  const [reasons, setReasons] = useState<readonly string[]>([]);
  const close = useCallback(() => {
    setOpen(false);
    triggerRef.current?.focus();
  }, [triggerRef]);
  const told = useRef(new Set<string>());

  // Read while open, and again when an item's refusal changes under it. A
  // grant that answers after the press turns a row grey with the panel up.
  useEffect(() => {
    const items = panel.current;
    if (!open || !items) {
      return;
    }
    const read = () => {
      const next = borrowedReasons(items);
      setReasons((was) =>
        was.length === next.length && was.every((text, i) => text === next[i])
          ? was
          : next,
      );
    };
    const check = () => {
      read();
      // The rows are the caller's components, so only what they drew can say
      // whether the menu keeps its contract. Told once each, in development.
      for (const fault of import.meta.env.DEV
        ? menuFaults(items, glyphs)
        : []) {
        if (!told.current.has(fault)) {
          told.current.add(fault);
          console.error(`OverflowMenu "${label}": ${fault}`);
        }
      }
    };
    check();
    const watch = new MutationObserver(check);
    watch.observe(items, {
      subtree: true,
      childList: true,
      attributeFilter: ["disabled", "aria-disabled", "aria-describedby"],
    });
    return () => watch.disconnect();
  }, [open, glyphs, label]);

  // The panel is portalled to the end of its layer, so without moving focus in,
  // Tab reaches the next row's trigger before this menu's items.
  useDialogFocus({
    open,
    onClose: () => setOpen(false),
    container: panel,
    returnFocusTo: () => triggerRef.current,
  });

  useEffect(() => {
    if (!open) {
      return;
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape") {
        return;
      }
      // A dialog or panel opened from this menu owns Escape while it is up.
      // Closing both layers on one keypress would take the reader back past
      // the menu they were choosing from. They would then have to reopen it to
      // pick something else.
      if (
        coveredByDialog(triggerRef.current) ||
        panelsOpenedFrom(panel.current).length > 0
      ) {
        return;
      }
      close();
    };
    const onPointer = (event: MouseEvent) => {
      if (!(event.target instanceof Node)) {
        return;
      }
      // A toast, a dialog or a panel this menu opened is portalled out of it. A
      // click inside one looks like a click outside the menu. Closing on
      // those would hide the item it has to give focus back to when it closes.
      if (pressedInLayerAbove(event.target, layer, panel.current)) {
        return;
      }
      const { target } = event;
      // A press on the trigger's label comes again as a click on the trigger.
      const labels = [...(triggerRef.current?.labels ?? [])];
      const inside = [wrap.current, panel.current, ...labels];
      if (!inside.some((part) => part?.contains(target))) {
        setOpen(false);
      }
    };
    globalThis.addEventListener("keydown", onKey);
    globalThis.addEventListener("mousedown", onPointer);
    return () => {
      globalThis.removeEventListener("keydown", onKey);
      globalThis.removeEventListener("mousedown", onPointer);
    };
  }, [open, layer, close, triggerRef]);

  const openFromKeys = (event: ReactKeyboardEvent<HTMLButtonElement>) => {
    if (event.key === "ArrowDown" && !open && !pending) {
      event.preventDefault();
      join();
      setEverOpened(true);
      setOpen(true);
    }
  };
  const triggerProps = {
    id: triggerId,
    ref: triggerRef,
    "aria-haspopup": "menu" as const,
    "aria-expanded": open,
    "aria-controls": panelId,
    "aria-label": verbName(word, label),
    "aria-describedby": describedBy,
    title: label,
    pending,
    onClick: () => {
      join();
      setEverOpened(true);
      setOpen((was) => !was);
    },
    onKeyDown: openFromKeys,
  };

  return (
    <div
      className={
        inline ? "overflow-menu overflow-menu-inline" : "overflow-menu"
      }
      ref={joinLayer}
    >
      {/* A disclosure, not an ARIA menu. `role="menu"` promises arrow-key
          navigation and a roving tabstop; the items here are the caller's own
          buttons — each running its own verb, opening its own dialog or setting
          its own switch — and Tab through them is the behaviour a reader
          actually gets. The rows below are DRAWN as a menu, which changes
          nothing about that: the look is what tells a reader these are choices
          in a list, and the announcement still has to describe what the
          keyboard will really do. Announcing a menu we do not implement is
          worse than announcing the expandable region we do. */}
      {/* `iconOnly`: the ellipsis is the whole label, so the control is the
          catalog's --controlHeight square and its geometry is the button's. */}
      {text !== undefined && face === "chip" ? (
        <ChipTrigger {...triggerProps} icon={icon}>
          {text}
        </ChipTrigger>
      ) : text === undefined ? (
        // The glyph is the whole face, so its name shows as IconAction's
        // does; the tip portals out, so the button stays the wrapper's child.
        <>
          <Button
            iconOnly
            variant={bare ? "bare" : "ghost"}
            {...triggerProps}
            {...tipTrigger}
            // The tip shows the name the label already gives, so it describes nothing.
            aria-describedby={describedBy}
            title={undefined}
          >
            {icon}
            {word && (
              <span className="verb-word" aria-hidden="true">
                {word}
              </span>
            )}
          </Button>
          {tip}
        </>
      ) : (
        <Button
          className={face === "pill" ? "overflow-menu-labelled" : undefined}
          {...triggerProps}
        >
          {face === "pill" && icon}
          {text}
          {face === "button" && icon}
        </Button>
      )}
      {/* Hidden, never unmounted once mounted: the items own their dialogs, and
          `hidden` takes them out of the tab order. When they first mount is
          `keepMounted`'s question. */}
      {createPortal(
        // biome-ignore lint/a11y/noStaticElementInteractions: not a control — it observes presses on the caller's controls inside it, and walks them with the arrows
        <div // NOSONAR: listener observes activation of the caller's own buttons; the panel itself is not pressable
          id={panelId}
          ref={panel}
          className="overflow-menu-items"
          hidden={!open}
          onKeyDown={walkItems}
          style={{
            top: `${at.top}px`,
            left: `${at.left}px`,
            maxHeight: `${at.maxHeight}px`,
          }}
          onClick={(event) => {
            // React bubbles a press inside an item's own dialog to here through
            // the portal; only a press inside this panel's DOM chose an item.
            if (
              !(event.target instanceof Element) ||
              !event.currentTarget.contains(event.target)
            ) {
              return;
            }
            // A control was pressed, not merely the panel. The caller also puts
            // prose in here: the one sentence saying why an archived record
            // refuses these verbs. A click landing on a paragraph has chosen
            // nothing. A refused item never arrives at all: `Button` stops the
            // press it refuses.
            // Focus moves to the trigger inside the press, before any dialog
            // the item opened mounts, so that dialog hands focus back to it.
            const item = event.target.closest("button, a");
            if (item && !isSetting(item)) {
              close();
            }
          }}
        >
          {reasons.map((reason) => (
            <p key={reason} className="t-caption">
              {reason}
            </p>
          ))}
          <CloseMenu.Provider value={close}>
            <MenuRows glyphs={glyphs}>
              {(keepMounted || everOpened) && layer !== null && children}
            </MenuRows>
          </CloseMenu.Provider>
        </div>,
        layer ?? document.body,
      )}
    </div>
  );
}

/**
 * One group of a menu's rows, in the order Act, Organise, Inspect, Admin,
 * Remove. Its separator shows only when a group above it holds a row. A group
 * whose rows all hid draws nothing (atoms.css), so a row may still hide itself
 * by grant.
 */
export function MenuGroup({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <div className="overflow-menu-group">
      <hr className="overflow-menu-sep" />
      {children}
    </div>
  );
}

/** A chip that opens the menu: a fact in a line of chips that is also a verb,
 *  such as a task's reminder. While a write it started is out, it refuses the
 *  press but keeps focus, which a chosen item hands back to it. */
function ChipTrigger({
  icon,
  pending,
  children,
  onClick,
  ...button
}: Omit<ComponentPropsWithRef<"button">, "children"> &
  Readonly<{ icon: ReactNode; pending: boolean; children: ReactNode }>) {
  return (
    <button
      type="button"
      {...button}
      className={`${chipClass({ "chip-dense": true })} chip-link`}
      aria-disabled={pending || undefined}
      aria-busy={pending || undefined}
      onClick={pending ? undefined : onClick}
    >
      <ChipFace mark={icon}>{children}</ChipFace>
    </button>
  );
}
