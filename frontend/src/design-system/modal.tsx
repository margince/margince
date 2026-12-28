// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";
import { useT } from "../i18n";
import { ClosesWithPage } from "../lib/pageleave";
import { useShortcutHandler } from "../lib/shortcuts";
import { UnsavedContext, useUnsavedRegistry } from "../lib/unsavedclaims";
import { useBackdropDismiss } from "./backdrop";
import { Button, OutsideMenu } from "./button";
import { ConfirmModal } from "./confirmmodal";
import { useDialogFocus } from "./dialogfocus";
import { submitDialogForm } from "./dialogsubmit";
import { IconAction } from "./iconaction";
import { Maximize2, Minimize2, X } from "./icons";
import { usePresence } from "./presence";
import { OnPaper } from "./voiceend";
import "./atoms.css";

type CloseThrough = (leave: () => void) => void;

// Runs `leave` unless a write the dialog started is out. It is for a Cancel the
// dialog's children draw, which discards a draft without asking. Null outside a dialog.
const DialogCloseContext = createContext<CloseThrough | null>(null);

export function useDialogClose(): CloseThrough | null {
  return useContext(DialogCloseContext);
}

// The one dialog, and its own file because it is no longer one component: a
// portal, a focus contract, a presence contract, an exit choreography and the
// way out drawn over its corner. It sat in atoms.tsx while it was a box with
// children in it, and a reader looking for any of the five had to walk two
// thousand lines of unrelated primitives to find out which of them owned it.
//
// `atoms` re-exports it, so nothing that imports it had to change.

// Each intent is one shape and one width token in tokens.css. Pick by what the
// reader does there; the README's Overlays table says which is which.
export const MODAL_INTENTS = [
  "confirm",
  "form",
  "drawer",
  "drawer-reading",
  "full",
] as const;
export type ModalIntent = (typeof MODAL_INTENTS)[number];

// A drawer covers its intent's width or, once the reader expands it, the
// window less the gutter it floats in.
export type DrawerSpan = "intent" | "window";
type DrawerIntent = "drawer" | "drawer-reading";

// Only a drawer can be expanded: a centred dialog asks about the page behind
// it, and the lightbox already takes the glass.
type Expansion =
  | Readonly<{
      intent: DrawerIntent;
      span?: DrawerSpan;
      /** Makes the drawer expandable; the caller keeps the span it reports. */
      onSpanChange?: (span: DrawerSpan) => void;
      /** As tall as its content, up to the glass, for a drawer that reads short. */
      fit?: boolean;
    }>
  | Readonly<{
      intent: Exclude<ModalIntent, DrawerIntent>;
      span?: never;
      onSpanChange?: never;
      fit?: never;
    }>;

// A form with more fields than this is worked through in a drawer.
export const FORM_DIALOG_MAX_FIELDS = 6;
export function intentForFieldCount(fields: number): "form" | "drawer" {
  return fields <= FORM_DIALOG_MAX_FIELDS ? "form" : "drawer";
}

export function Modal({
  open,
  onClose,
  labelledBy,
  describedBy,
  intent,
  span = "intent",
  onSpanChange,
  fit = false,
  returnFocusTo,
  initialFocusTo,
  closeReason,
  closeDisabled,
  closeHeld,
  unsaved = false,
  unsavedBody,
  commitSubmits = intent === "form",
  children,
}: Readonly<{
  open: boolean;
  onClose: () => void;
  labelledBy: string;
  /** A line under the title that says what the dialog is about. */
  describedBy?: string;
  // Resolve at close time when a mutation replaces the opener (for example,
  // Deactivate becoming Reactivate). A callback can find the newly mounted control.
  returnFocusTo?: () => HTMLElement | null;
  /** The writing field can take focus before supporting context controls. */
  initialFocusTo?: () => HTMLElement | null;
  /**
   * Why the dialog cannot be left YET — an unfinished field edit, a choice the
   * reader has started and not landed.
   *
   * It refuses the close control, stands as a line under it, and is what its
   * `aria-describedby` names. A dialog whose door is simply dead is a dead end,
   * and a `title` on a disabled button reaches nobody. Escape and the backdrop
   * are unaffected: this refuses the one control that would otherwise look
   * available, not the reader's way out of a surface covering their page.
   */
  closeReason?: string;
  /** Holds the X, Escape and the backdrop while a write the dialog started is out. */
  closeDisabled?: boolean;
  /**
   * Read at the moment of a close. A write started this very tick has not
   * rendered `closeDisabled` yet, and a close in that gap would drop it.
   */
  closeHeld?: () => boolean;
  /**
   * The caller holds an unsaved draft of this dialog's form. A form inside the
   * dialog claims one with `useUnsavedGuard` instead.
   */
  unsaved?: boolean;
  /** What closing loses, when it is not what the reader typed: its question offers Cancel. */
  unsavedBody?: string;
  /** ⌘/Ctrl+Enter presses the submit of the form it holds. */
  commitSubmits?: boolean;
  children: ReactNode;
}> &
  Expansion) {
  const t = useT();
  const dialog = useRef<HTMLDivElement | null>(null);
  const overlay = useRef<HTMLDivElement | null>(null);
  // The exit animation needs the dialog to still be on the page to play on, and
  // React would have unmounted it on the render that closed it. `state` is what
  // the stylesheet selects the exit with; `mounted` outlives `open` by exactly
  // as long as that exit takes, and by nothing at all where nothing animates.
  const { mounted, state } = usePresence({ open, element: overlay });
  const enclosing = useContext(UnsavedContext);
  const drafts = useUnsavedRegistry(enclosing);
  const [asking, setAsking] = useState(false);
  // A caller that closes the dialog itself leaves no question behind for the next open.
  if (!open && asking) {
    setAsking(false);
  }
  // The X, Escape and the backdrop all close through here, so each one asks
  // before it throws away a draft. A save closes through the caller instead.
  const dirty = unsaved || drafts.dirty;
  const requestClose = useCallback(() => {
    if (closeDisabled || closeHeld?.()) return;
    if (dirty) {
      setAsking(true);
    } else {
      onClose();
    }
  }, [closeDisabled, closeHeld, dirty, onClose]);
  const closeThrough = useCallback<CloseThrough>(
    (leave) => {
      if (closeDisabled || closeHeld?.()) return;
      leave();
    },
    [closeDisabled, closeHeld],
  );
  // The palette shares keyboard behavior without sharing modal chrome. Keyed on
  // `open`, not on `mounted`: focus goes back to the opener the moment the
  // reader dismisses the dialog, rather than waiting out an animation they have
  // already finished with.
  useDialogFocus({
    open,
    onClose: requestClose,
    container: dialog,
    returnFocusTo,
    initialFocusTo,
    overlay,
  });
  const leaving = state === "closing";
  const backdrop = useBackdropDismiss(requestClose, leaving);
  useShortcutHandler(
    "dialog.submit",
    () => {
      if (dialog.current) {
        submitDialogForm(dialog.current);
      }
    },
    open && commitSubmits,
  );

  if (!mounted) {
    return null;
  }
  const box = fit
    ? `${modalClass(intent, span)} modal-drawer-fit`
    : modalClass(intent, span);
  const wide = span === "window";
  // Portalled to the document body rather than rendered in place: a dialog
  // opened from inside a collapsed container — the record header's overflow
  // menu — would otherwise be hidden along with it, and the click that opened
  // the dialog is the same click that collapses the menu.
  return createPortal(
    <div // NOSONAR: backdrop dismiss only; keyboard path (Esc) handled by the effect above
      className={
        box?.split(" ").includes("modal-drawer")
          ? "overlay overlay-right"
          : "overlay"
      }
      data-state={state}
      // `inert` stops Tab and hit testing now. An inert node keeps its role, so
      // `useDialogFocus` adds `aria-hidden` once focus is out of it.
      inert={leaving}
      ref={overlay}
      {...backdrop}
    >
      <div
        // NOSONAR: styled modal overlay driven by React state, not a native <dialog>; conversion would change focus/backdrop behavior
        role="dialog"
        aria-modal="true"
        aria-labelledby={labelledBy}
        aria-describedby={describedBy}
        className={box}
        ref={dialog}
        // Focusable so a dialog whose body is pure text still receives focus
        // when it opens, rather than leaving it on the page behind.
        tabIndex={-1}
      >
        <UnsavedContext.Provider value={drafts}>
          <DialogCloseContext.Provider value={closeThrough}>
            {/* A dialog is no part of the paper it was opened from. */}
            <OnPaper value={false}>
              <OutsideMenu>{children}</OutsideMenu>
            </OnPaper>
          </DialogCloseContext.Provider>
        </UnsavedContext.Provider>
        {/* A draft the page's guard holds is the guard's question to ask. */}
        <ClosesWithPage
          open={open}
          close={requestClose}
          held={enclosing?.dirty ?? false}
        />
        {/* LAST in the DOM, and the position is the whole point: the first Tab
            into a dialog lands on its content, and the way out is the final
            stop rather than the one a reader has to pass to reach the form.
            Drawn at the corner over whatever the dialog put there, which is why
            the heads below reserve an end padding for it.

            `data-dialog-close` is how `useDialogFocus` tells the door from the
            controls a dialog is FOR: it is a tab stop, and never the one a
            reader is put down on when the dialog opens. Expand and Collapse
            share that corner and that rule: they change the window, not the
            work in it. */}
        <div className="modal-close" data-dialog-close>
          {onSpanChange && (
            <IconAction
              label={wide ? t("common.collapse") : t("common.expand")}
              icon={
                wide ? (
                  <Minimize2 aria-hidden="true" />
                ) : (
                  <Maximize2 aria-hidden="true" />
                )
              }
              onClick={() => onSpanChange(wide ? "intent" : "window")}
            />
          )}
          <CloseControl
            reason={closeReason}
            disabled={closeDisabled}
            onClose={requestClose}
          />
        </div>
      </div>
      {/* Portalled to the body on its own; it sits here only for React. */}
      <DiscardDraftQuestion
        open={open && asking}
        body={unsavedBody ?? t("unsaved.dialogBody")}
        keepLabel={unsavedBody === undefined ? undefined : t("create.cancel")}
        onKeep={() => setAsking(false)}
        onDiscard={() => {
          setAsking(false);
          onClose();
        }}
      />
    </div>,
    document.body,
  );
}

// Refused, it draws no tip: `Button` prints the reason under it, and a tip
// opening downwards at the top of the window would cover that line.
function CloseControl({
  reason,
  disabled,
  onClose,
}: Readonly<{ reason?: string; disabled?: boolean; onClose: () => void }>) {
  const t = useT();
  const glyph = <X aria-hidden="true" />;
  return reason === undefined ? (
    <IconAction
      label={t("common.close")}
      icon={glyph}
      disabled={disabled}
      onClick={onClose}
    />
  ) : (
    <Button iconOnly aria-label={t("common.close")} reason={reason}>
      {glyph}
    </Button>
  );
}

// Written as branches because dialoglayout.ts runs them to learn each box.
function modalClass(intent: ModalIntent, span: DrawerSpan) {
  if (intent === "confirm") return "modal modal-confirm";
  if (intent === "form") return "modal modal-form";
  if (intent === "drawer") {
    return span === "window"
      ? "modal modal-drawer modal-drawer-window"
      : "modal modal-drawer";
  }
  if (intent === "drawer-reading") {
    return span === "window"
      ? "modal modal-drawer modal-drawer-wide modal-drawer-window"
      : "modal modal-drawer modal-drawer-wide";
  }
  if (intent === "full") return "modal modal-full";
}

/** The question a dirty close asks, for a dialog and for a form open inside one. */
export function DiscardDraftQuestion({
  open,
  body,
  keepLabel,
  onKeep,
  onDiscard,
}: Readonly<{
  open: boolean;
  // What closing loses, in the caller's words; the title alone asks it.
  body?: string;
  // The way back where the reader typed nothing, such as a secret not yet copied.
  keepLabel?: string;
  onKeep: () => void;
  onDiscard: () => void;
}>) {
  const t = useT();
  return (
    <ConfirmModal
      open={open}
      title={t("unsaved.title")}
      confirmLabel={t("unsaved.discard")}
      cancelLabel={keepLabel ?? t("unsaved.keepEditing")}
      confirmVariant="danger"
      // Closing the question keeps the draft, as `UnsavedGuard`'s does.
      onClose={onKeep}
      onConfirm={onDiscard}
    >
      {body && <p>{body}</p>}
    </ConfirmModal>
  );
}
