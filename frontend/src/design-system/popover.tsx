// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A short answer, on the spot, on click.
//
// Not a Disclosure. A disclosure adds its content to the page, which is right
// when the content is the next thing to read and wrong when it is an aside: on
// a row of readings the reading a contact opened grew and the three beside it
// jumped down the page, so checking what one figure rests on moved the other
// three out from under the eye that was comparing them. A popover leaves the
// page where it was.
//
// Not a Tooltip either. A tooltip appears on hover, says one line, and cannot
// be reached by touch or by a keyboard reader who wants to stay in it. What
// goes in here is a paragraph or a small list — evidence, worth reading at the
// reader's pace, and sometimes carrying a link.
//
// The panel is portalled to the body and positioned against the trigger, for
// the reason the overflow menu is (atoms.tsx): a card clips its own overflow
// so a full-bleed row keeps the card's radius, and a panel opened inside one
// near the card's edge loses exactly the part it was opened for.

import {
  type ComponentPropsWithRef,
  type ReactNode,
  type PointerEvent as ReactPointerEvent,
  useCallback,
  useId,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";
import { useFoldedViewport } from "../lib/viewport";
import { useAnchoredToTrigger } from "./anchored";
import { Button, type ButtonVariant } from "./atoms";
import { Heading } from "./heading";
import { useHoverIntent } from "./hoverintent";
import { Modal } from "./modal";
import { usePanelDismiss } from "./popoverdismiss";
import { usePortalPanelFocus } from "./portalfocus";
import { useTopLayer } from "./toplayer";
import "./popover.css";

/**
 * Popover is one trigger and the aside behind it.
 *
 * The trigger is a button carrying `label`, styled by `className` so a caller
 * can seat it in the line it belongs to. The panel is labelled BY that button,
 * so a screen reader announces what was opened rather than reading a floating
 * paragraph with no title.
 */
export function Popover({
  label,
  className,
  variant,
  disabled,
  reasonId,
  onHover,
  open: openProp,
  onOpenChange,
  dialog,
  panelClassName,
  width = "default",
  align = "start",
  pinned = false,
  children,
}: Readonly<{
  label: ReactNode;
  className?: string;
  // Refuses to OPEN. For a trigger whose surroundings have stood down — the
  // caret beside a verb whose write is in flight — where the panel behind it
  // can answer nothing, so revealing it hands the reader a list of controls
  // that all refuse the press and a keyboard reader a panel focus cannot enter.
  //
  // Three things it deliberately does NOT do.
  //
  // It never closes a panel already open. The panel may hold the very control
  // that started the write, and that control is `pending` rather than
  // `disabled` precisely so the reader keeps their place; taking the panel out
  // from under them would drop the focus that state exists to protect.
  //
  // It never disables an OPEN trigger — the guard below reads `disabled &&
  // !open` — because Escape and the click-outside both hand focus back to it,
  // and `.focus()` on a natively disabled button is a silent no-op. A reader
  // who was inside the panel would be left on `<body>`.
  //
  // And it is never `pending`. A trigger that only reveals starts no write, so
  // an `aria-busy` on it would claim one; `Button`'s contract (atoms.tsx) draws
  // the mark on the control that was pressed and disables the rest.
  disabled?: boolean;
  // Also opens when the pointer SETTLES on the trigger, and closes when it
  // leaves. For an aside a reader takes in on the way past — the receipt under
  // a reading — where a click is a step they should not have to take. Off by
  // default: a panel that carries controls has to be reachable and stay put,
  // and one that opens under a passing cursor is neither.
  //
  // The click stays either way. Hover is not an affordance a touch screen or a
  // keyboard has, and a control that only answered a pointer would answer
  // nobody else.
  onHover?: boolean;
  // Draws the trigger as a full control rather than as text in the line it
  // sits in — the caret half of a split button, a toolbar verb. Absent, the
  // trigger inherits the type around it and is marked pressable by its own
  // caret and its hover, which is what a receipt under a reading wants.
  variant?: ButtonVariant;
  /** A sentence elsewhere on the page that says why the trigger is refused;
   *  it refuses to open the way `disabled` does, and names its reason. */
  reasonId?: string;
  /** Controlled: the caller holds the open state and hears every change. */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** The panel holds controls to work in rather than prose to read, so it is
   *  a non-modal dialog and the trigger says it opens one. */
  dialog?: boolean;
  panelClassName?: string;
  /** `wide` is for a panel of rows that each carry a title and a verb on one
   *  line; prose asides stay `default`. */
  width?: "default" | "wide";
  /** `end` for a trigger at the end of its row, so the panel stays over it. */
  align?: "start" | "end";
  /** `panelClassName` places the panel, as the top bar does for every panel
   *  it opens, so it is not moved to the trigger. */
  pinned?: boolean;
  children: ReactNode;
}>) {
  const [ownOpen, setOwnOpen] = useState(false);
  const open = openProp ?? ownOpen;
  const setOpen = useCallback(
    (next: boolean) => {
      setOwnOpen(next);
      onOpenChange?.(next);
    },
    [onOpenChange],
  );
  const refused = (disabled === true || reasonId !== undefined) && !open;
  // How the panel came to be open. A press is a reader asking for it, and
  // focus follows; a passing pointer is not, and focus stays where it was.
  const [openedBy, setOpenedBy] = useState<"press" | "hover">("press");
  const trigger = useRef<HTMLButtonElement | null>(null);
  const panel = useRef<HTMLElement | null>(null);
  useTopLayer(panel, open);
  const panelId = useId();
  const triggerId = useId();
  // The leading edge by default, since words open a popover as often as a chip
  // does. A panel hung off the end of a full-width sentence lands at the margin.
  const at = useAnchoredToTrigger(open && !pinned, trigger, panel, align);

  // Focus, shared with the evidence mark's own portalled panel: into the panel
  // when a press opened it, back to the trigger if the close dropped it, and
  // Tab measured from where the trigger sits on the page rather than from where
  // the portal puts the panel. Never on a hover-opened panel — the pointer is
  // somewhere else and taking focus off what the reader was doing would be the
  // page grabbing at them.
  const panelFocus = usePortalPanelFocus({ open, openedBy, trigger, panel });

  const hover = useHoverIntent(
    () => {
      // The refusal reaches the SETTLE, not the pair. `disabled` is a rule
      // about opening, and the settled pointer is the second way in — the
      // native attribute on the trigger is not the guard, because a disabled
      // element still delivers pointer events in some browsers and the panel
      // spreads this same pair on itself. Only the open path is guarded: the
      // close one has to keep working, or a panel that was up when the caller
      // refused the trigger could never be left by the pointer that opened it.
      if (open || disabled === true || reasonId !== undefined) {
        return;
      }
      setOpenedBy("hover");
      setOpen(true);
    },
    () => setOpen(false),
    // The open flag is this popover's own: a close that fires after a
    // neighbour became the open one still has to land here, or the panel a
    // reader just left stays on the page.
    { ownsState: true },
  );
  // A press on a panel the pointer opened keeps it and takes focus into it,
  // so a reader who hovered, then clicked, is not shut out of its controls.
  const press = () => {
    setOpenedBy("press");
    setOpen(!open || openedBy === "hover");
  };
  // A finger has no hover: a tap is a press, and the pointer pair it also
  // fires must not open the panel a second time or shut it on lift.
  const pointer = onHover
    ? {
        onPointerEnter: (event: ReactPointerEvent) => {
          if (event.pointerType !== "touch") hover.onPointerEnter();
        },
        onPointerLeave: (event: ReactPointerEvent) => {
          if (event.pointerType !== "touch") hover.onPointerLeave();
        },
      }
    : {};

  // Focus goes back to the trigger through `panelFocus`, once the panel has
  // really gone: a controlled caller may refuse the close.
  const close = useCallback(() => setOpen(false), [setOpen]);
  usePanelDismiss({ open, anchor: trigger, panel, close });

  return (
    <>
      <PopoverTrigger
        id={triggerId}
        ref={trigger}
        variant={variant}
        className={withClass("popover-trigger", className)}
        refused={refused}
        reasonId={reasonId}
        aria-haspopup={dialog ? "dialog" : undefined}
        aria-expanded={open}
        // Only a panel on the page can be named; a closed one is not drawn.
        aria-controls={open ? panelId : undefined}
        onClick={press}
        {...pointer}
      >
        {label}
      </PopoverTrigger>
      {/* Rendered only while it is open. Nothing in here holds state a reader
          expects to find again — it is a paragraph of evidence — so unlike the
          overflow menu, which keeps items alive because they own dialogs,
          there is nothing to preserve across a close. */}
      {open &&
        createPortal(
          // A named section, or with `dialog` a NON-modal one: nothing here
          // traps focus or has to be dismissed before the page can be used
          // again, so it never claims `aria-modal`.
          <section
            id={panelId}
            ref={panel}
            popover="manual"
            className={withClass(
              withClass(
                "popover-panel",
                width === "wide" ? "popover-panel-wide" : undefined,
              ),
              panelClassName,
            )}
            role={dialog ? "dialog" : undefined}
            aria-labelledby={triggerId}
            {...pointer}
            {...panelFocus}
            style={
              pinned
                ? undefined
                : {
                    top: `${at.top}px`,
                    left: `${at.left}px`,
                    maxHeight: `${at.maxHeight}px`,
                  }
            }
          >
            {children}
          </section>,
          document.body,
        )}
    </>
  );
}

function withClass(own: string, extra: string | undefined): string {
  return extra ? `${own} ${extra}` : own;
}

function PopoverTrigger({
  variant,
  refused,
  reasonId,
  ...button
}: ComponentPropsWithRef<"button"> &
  Readonly<{ variant?: ButtonVariant; refused: boolean; reasonId?: string }>) {
  if (variant) {
    return (
      <Button
        {...button}
        variant={variant}
        disabled={refused}
        reasonId={refused ? reasonId : undefined}
      />
    );
  }
  return (
    <button
      type="button"
      {...button}
      disabled={refused}
      aria-describedby={refused ? reasonId : undefined}
    />
  );
}

/** Who opens the panel: its own trigger, or (`opener="caller"`) a control
 *  elsewhere on the page, such as a section's Edit link, with no trigger drawn. */
export type SheetOpener =
  | Readonly<{
      opener?: undefined;
      label: ReactNode;
      variant: ButtonVariant;
      className?: string;
      reasonId?: string;
      align?: "start" | "end";
      panelClassName: string;
      open: boolean;
      onOpenChange: (open: boolean) => void;
      onClose?: undefined;
      /** The phone sheet is as tall as what it holds, up to the glass. */
      fit?: boolean;
    }>
  | Readonly<{
      opener: "caller";
      open: boolean;
      onClose: () => void;
      onOpenChange?: undefined;
    }>;

/** A non-modal `Popover`, or below the fold a drawer `Modal` headed by `title`.
 * There a panel anchored to a small trigger leaves no room for the keyboard.
 * Opened by a caller, it is that drawer at every width: no trigger to anchor to. */
export function PopoverSheet(
  props: Readonly<{
    title: string;
    children: ReactNode;
  }> &
    SheetOpener,
) {
  // Modal's own fold, so no width draws a panel the sheet would also draw.
  const phone = useFoldedViewport();
  if (props.opener === "caller") {
    return (
      <SheetModal title={props.title} open={props.open} onClose={props.onClose}>
        {props.children}
      </SheetModal>
    );
  }
  const {
    label,
    title,
    variant,
    className,
    reasonId,
    align,
    panelClassName,
    open,
    onOpenChange,
    fit = false,
    children,
  } = props;
  if (!phone) {
    return (
      <Popover
        label={label}
        variant={variant}
        className={className}
        reasonId={reasonId}
        align={align}
        open={open}
        onOpenChange={onOpenChange}
        dialog
        panelClassName={panelClassName}
      >
        {children}
      </Popover>
    );
  }
  return (
    <>
      <Button
        variant={variant}
        className={className}
        reasonId={reasonId}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => onOpenChange(true)}
      >
        {label}
      </Button>
      <SheetModal
        title={title}
        open={open}
        onClose={() => onOpenChange(false)}
        fit={fit}
      >
        {children}
      </SheetModal>
    </>
  );
}

function SheetModal({
  title,
  open,
  onClose,
  fit = false,
  children,
}: Readonly<{
  title: string;
  open: boolean;
  onClose: () => void;
  fit?: boolean;
  children: ReactNode;
}>) {
  const titleId = useId();
  return (
    <Modal
      intent="drawer"
      open={open}
      onClose={onClose}
      labelledBy={titleId}
      fit={fit}
    >
      <Heading size="large" id={titleId} className="t-h2 modal-title">
        {title}
      </Heading>
      {children}
    </Modal>
  );
}
