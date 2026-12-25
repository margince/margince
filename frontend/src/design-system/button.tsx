import { LoaderCircle, Lock } from "lucide-react";
import {
  type ComponentPropsWithRef,
  createContext,
  type ReactNode,
  useContext,
  useId,
} from "react";
import { ActionGlyph, type ActionKey } from "./actionicons";
import { describedByIds } from "./describedby";
import { swallowWhileBusy, useSinglePress } from "./presslatch";
import { SparksMark } from "./sparksmark";
import { atRegionVolume, useQuietVerbs } from "./verbvolume";

// `federated` is the door into another company's sign-in: full-width,
// unfilled, and carrying that company's own mark. It is a variant rather than a
// screen's own control because the alternative was tried. The sign-in surface
// hand-rolled a button with its own border, fill, radius, weight, padding,
// hover, focus and two dim states. A control that redeclares every one of a
// variant's properties has left the design system rather than reused it.
/**
 * How loud a control is, and on whose behalf it acts.
 *
 * `ai` and `aiQuiet` say the press starts a model, and the ✦ alone says so.
 * `aiQuiet`, a ghost with a violet ✦, is the normal one. `ai` is `primary`
 * with the ✦ in its own ink, for the one main step of a form or dialog. An
 * agent's destructive verb is still danger. Accepting a proposal is `primary`.
 *
 * `link` is the quietest rung: the text affordance `.link-button` already draws
 * for an `<a>` or a hand-rolled `<button>`. A verb reaches it through this
 * component when it also needs what only this component gives: the refusal
 * contract and the `pending` one. It wears that same class rather than a look
 * of its own, so the two spellings of a link affordance cannot drift apart.
 * `iconOnly` says nothing here: the class has no fill, no width floor and no
 * control height for it to shrink.
 */
export type ButtonVariant =
  | "primary"
  | "ghost"
  | "danger"
  | "federated"
  | "ai"
  | "aiQuiet"
  | "link";

/**
 * The turning mark a control shows while a write it started is in flight.
 *
 * Exported because `Switch` carries the same state and must draw it the same
 * way. It is sized by whatever control hosts it (`.btn svg` draws
 * --controlIcon), so it takes no size prop. It is decorative: `aria-busy` on
 * the control is the fact, and a glyph that announced itself would say it
 * twice.
 */
export function BusyMark({ className }: Readonly<{ className?: string }>) {
  return (
    <LoaderCircle
      className={["busy-mark", className ?? ""].filter(Boolean).join(" ")}
      aria-hidden="true"
    />
  );
}

/**
 * `bare` is the catalog's `.iconbtn` reached through this component: no fill and
 * no edge, for a glyph among glyphs such as the top strip's. With no edge to
 * hold a word it compiles only as a square glyph button.
 */
type ButtonShape =
  | {
      variant: "bare";
      /** The whole label is the glyph; the next arm says what that owes. */
      iconOnly: true;
      align?: never;
    }
  | {
      /** An AI verb always shows its ✦, so it never takes a glyph of its own. */
      variant: "ai" | "aiQuiet";
      iconOnly?: false;
      align?: "center" | "start";
      action?: never;
    }
  | {
      variant?: Exclude<ButtonVariant, "ai" | "aiQuiet">;
      /**
       * This button's whole label is its icon, so it drops the width floor that
       * keeps a short word readable and becomes square. The caller still owes
       * it an accessible name (`aria-label` or a visually-hidden child),
       * because a glyph announces as nothing.
       */
      iconOnly: true;
      align?: never;
    }
  | {
      variant?: ButtonVariant;
      iconOnly?: false;
      /**
       * Where the label's lines sit in the button. `start` is for a label that
       * is data standing in running text, so a wrapped line reads from its edge.
       */
      align?: "center" | "start";
    };

type ButtonBase = ComponentPropsWithRef<"button"> & ButtonShape;

export function Button({
  variant = "ghost",
  iconOnly,
  align = "center",
  className,
  reason,
  reasonId,
  unavailable,
  pending,
  waiting,
  busyLabel,
  disabled,
  action,
  ...rest
  // `ComponentPropsWithRef`, not the bare attribute set, for the same reason
  // `TextInput` takes it. A caller that has to move focus to this control
  // needs the node. So does one restoring focus here after a dialog its own
  // mutation removed the opener of. React 19 passes `ref` as an ordinary prop
  // to a function component, so this costs nothing but the type.
}: ButtonBase & {
  /**
   * The verb's key in `ACTION_ICONS`. Its glyph leads the label only as a row
   * of a `glyphs="action"` menu; anywhere else the button keeps its face.
   */
  action?: ActionKey;
  /**
   * Why this action is unavailable. Passing it disables the button and points
   * the control at the explanation with `aria-describedby`. No screen reader
   * announces a `title` on a disabled button, and a disabled button cannot be
   * focused. So a reason living only in `title` reaches nobody who needed it.
   * `Switch.reason` carries the same contract.
   *
   * STATE-4a decides when to use it. A control blocked by state rather than
   * permission (an archived record, a frozen setting) stays visible and says
   * why. The reason is the information, and it can change.
   */
  reason?: string;
  /**
   * The id of an element already on the page carrying that explanation, for
   * a surface where several controls are refused by one fact. Printing the
   * same sentence beside every control states it as many times as there are
   * buttons. Naming it once and pointing every control at it says it once
   * and still reaches a screen reader from each of them.
   */
  reasonId?: string;
  /**
   * A control the installation advertises and cannot complete.
   *
   * This is the resting refusal. What separates it from the other two is how
   * long it lasts. `disabled` is a precondition that clears, and the control
   * comes back. `pending` is a wait measured in seconds. This is a door drawn
   * because the installation offers it with nothing behind it yet. It refuses
   * the press by itself, the way `reason` does, so the dead treatment cannot
   * end up drawn over a live control.
   *
   * It carries no sentence of its own; a caller that has one passes `reason`
   * as well and gets both. The surface that needs this state may have nothing
   * it is allowed to say. The federated sign-in button is named by the
   * installation's own label, and a provider it advertises is not ours to
   * explain. So the drawing is the whole claim, which is why it is a deeper
   * fade than `disabled` rather than the same one.
   */
  unavailable?: boolean;
  /**
   * Whether a write this button started is still in flight.
   *
   * It does not set `disabled`, and that is the whole contract. Disabling the
   * control the reader has just pressed detaches focus (Chrome and Safari drop
   * it to `<body>`). The reader then loses their place at the moment the app
   * has something to tell them. An `aria-busy` announcing the wait lands on a
   * control nobody is on. `aria-disabled` refuses the second press while
   * keeping the button focusable. Focus stays where the reader put it, and the
   * state is announced from there. The press itself is swallowed in the
   * handler, since `aria-disabled` is a promise to assistive technology and
   * not something the browser enforces.
   *
   * The label does not change while this is set. The mark and `aria-busy`
   * already say "working". Swapping "Save" for "Saving…" says it a second time
   * and renames a focused control mid-press, which a screen reader re-reads.
   * So a caller passes one label and lets the state carry the rest.
   *
   * `reason` and `disabled` both outrank it. A control nobody may press cannot
   * also be mid-press, and drawing the mark there would claim a write nobody
   * started. That precedence is not cosmetic: a button carrying both
   * `disabled` and `pending` would be natively disabled. That drops the focus
   * this whole prop exists to keep, while it announces itself busy to a reader
   * who is no longer on it.
   */
  pending?: boolean;
  /**
   * This button waits on something it did not start: data still loading, or
   * another control's write. Refused through `aria-disabled` so focus stays
   * put, with no busy mark and no sentence. Its fill and ink fade to half; its
   * focus ring does not. `reason`, `disabled`, `unavailable` and `pending` all
   * outrank it.
   */
  waiting?: boolean;
  /**
   * What is happening, for a reader who cannot see the mark.
   *
   * `aria-busy` is the machine-readable state, and this makes no claim that it
   * is spoken. ARIA defines it as "the element is being modified, and assistive
   * technology may want to wait before exposing the change". That is
   * permission to defer, not an instruction to announce. Nothing obliges a
   * screen reader to say anything about it.
   *
   * So a screen that has something worth saying passes the sentence here. It
   * is added to `aria-describedby` while the write is out. Focus is on this
   * control, which is the premise of the whole prop. A description arriving on
   * the focused element is announced, where a changed name would make the
   * reader re-hear the button itself. Copy arrives translated, like everything
   * else here.
   *
   * Optional because most buttons have nothing to add beyond "working". Not on
   * `Switch` yet: no surface has needed it there, and a prop with no caller is
   * an API nobody has tested.
   */
  busyLabel?: string;
}) {
  const ownReasonId = useId();
  const busyLabelId = useId();
  const singlePress = useSinglePress(pending);
  const drawn = atRegionVolume(variant, useQuietVerbs());
  const marked = drawn === "ai" || drawn === "aiQuiet";
  const refused = reason !== undefined || reasonId !== undefined;
  const classes = [
    "btn",
    faceClass(drawn),
    iconOnly ? "btn-icon" : "",
    unavailable ? "btn-unavailable" : "",
    className ?? "",
  ]
    .filter(Boolean)
    .join(" ");
  // Every way this control can be barred, in one value, because `disabled` and
  // `busy` both have to agree about it. Refusal beats busy in all its
  // spellings, `disabled` included. Otherwise a caller passing both gets a
  // natively disabled button with focus gone. It announces itself busy and
  // draws the dimmed refused chrome with a spinner turning inside it, the
  // failure `pending` exists to prevent. `unavailable` joins them for the same
  // reason: a door with nothing behind it cannot also be mid-press. `Switch`
  // reads the same way.
  const barred = refused || disabled === true || unavailable === true;
  const held = heldBy(barred, pending, waiting);
  const busy = held === "busy";
  // Everything this component computes for itself is destructured out of
  // `rest`, so a caller's props cannot land on top of it. That is not tidiness.
  // A `disabled={false}` passed alongside `reason` would re-enable a control
  // the reason contract promises is refused. A caller's `aria-describedby`
  // would drop the pointer to the sentence saying why. An `onClick` surviving
  // `pending` would let a second press through a button that is already
  // writing. `aria-busy` and `aria-disabled` join them because this component
  // owns that state. A caller setting either by hand describes something
  // Button already describes, and the two can only disagree.
  const {
    "aria-describedby": callerDescribedBy,
    "aria-busy": _callerBusy,
    "aria-disabled": _callerAriaDisabled,
    onClick,
    children,
    ...attrs
  } = rest;
  const glyph = useActionMark(action, iconOnly === true, busy);
  const leading = useLeadingMark(refused, marked);
  const describedBy = describedByFor({
    callerDescribedBy,
    reason,
    reasonId,
    ownReasonId,
    busyLabelId: busy && busyLabel !== undefined ? busyLabelId : undefined,
  });
  const button = (
    <button
      type="button"
      {...attrs}
      className={classes}
      data-align={align === "start" ? "start" : undefined}
      disabled={barred}
      aria-disabled={held !== undefined || undefined}
      aria-busy={busy || undefined}
      aria-describedby={describedBy}
      onClick={held ? swallowWhileBusy : singlePress(onClick)}
    >
      {busy && <BusyMark />}
      {leading}
      {glyph}
      {/* The children stay, always. An icon-only control has no room for two
          16px marks side by side, so the glyph is hidden, but in CSS, by the
          `.btn-icon` rule for a busy button. Dropping the children here would also
          drop the visually-hidden text that `iconOnly` documents as one of
          the two ways to name such a button. That would leave a focusable
          control with no accessible name at all. */}
      {children}
    </button>
  );
  return (
    <ButtonSentences
      reason={reason}
      reasonId={ownReasonId}
      busyLabel={busyLabel}
      busyLabelId={busyLabelId}
      busy={busy}
    >
      {button}
    </ButtonSentences>
  );
}

// Why a live control refuses the press while keeping focus. A bar outranks
// both, and a write this button started outranks a wait on its data.
function heldBy(
  barred: boolean,
  pending?: boolean,
  waiting?: boolean,
): "busy" | "waiting" | undefined {
  if (barred) {
    return undefined;
  }
  if (pending === true) {
    return "busy";
  }
  return waiting === true ? "waiting" : undefined;
}

/** Whether a menu's rows lead with their `action` glyph: all of them, or none. */
export type MenuGlyphs = "action" | "none";

// Null outside a menu. Inside one, the menu decides the glyphs for every row,
// so no row can draw one while its neighbours do not.
const MenuRowsGlyphs = createContext<MenuGlyphs | null>(null);

/** Marks an `OverflowMenu`'s rows: a refused row keeps its face and prints its reason as a line. */
export function MenuRows({
  glyphs,
  children,
}: Readonly<{ glyphs: MenuGlyphs; children: ReactNode }>) {
  return (
    <MenuRowsGlyphs.Provider value={glyphs}>{children}</MenuRowsGlyphs.Provider>
  );
}

/**
 * Ends a menu's rows for what an item opened. A dialog's buttons are buttons
 * again, with their lock and their own glyphs. React's context still runs on
 * through the portal.
 */
export function OutsideMenu({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <MenuRowsGlyphs.Provider value={null}>{children}</MenuRowsGlyphs.Provider>
  );
}

/**
 * The glyph a row leads with when it is no `Button action`, such as a link or
 * a component's own face. Same rule: only inside a menu that draws glyphs.
 */
export function useActionGlyph(action: ActionKey): ReactNode {
  return useContext(MenuRowsGlyphs) === "action" ? (
    <ActionGlyph action={action} />
  ) : null;
}

function useActionMark(
  action: ActionKey | undefined,
  iconOnly: boolean,
  busy: boolean,
): ReactNode {
  const glyphs = useContext(MenuRowsGlyphs);
  // A glyph leads only the rows of a menu of glyphs, where every row has one.
  // Inline, a verb among worded verbs would be the one line with a picture.
  if (action === undefined || glyphs !== "action") {
    return null;
  }
  // A glyph button's glyph is its label, so it stays under the turning mark.
  // A worded row gives its lead to the mark; refused, it keeps its glyph,
  // since the reason line says why.
  if (!iconOnly && busy) {
    return null;
  }
  return <ActionGlyph action={action} />;
}

// The mark before the label. A refused control gets a lock, which base.css
// keys its locked face on. Otherwise an AI verb gets its ✦.
function useLeadingMark(refused: boolean, marked: boolean): ReactNode {
  const asLine = useContext(MenuRowsGlyphs) !== null;
  if (refused) {
    return asLine ? null : <Lock aria-hidden="true" className="btn-lock" />;
  }
  return marked ? <SparksMark /> : null;
}

/**
 * The class a variant's face is drawn by. An AI verb wears the rules of the
 * face it shares, `primary` or `ghost`, rather than a copy of them. An anchor
 * drawn with the button classes takes its face from here too.
 */
export function faceClass(variant: ButtonVariant | "bare"): string {
  if (variant === "ai") return "btn-primary";
  return variant === "aiQuiet" ? "btn-ghost btn-aiQuiet" : `btn-${variant}`;
}

/**
 * What a Button's `aria-describedby` points at. It lives in one place because
 * three sources compete for it, and the precedence between them is the
 * contract. `reasonId` names an element the page already owns. `reason`
 * renders its own and outranks whatever the caller passed. A caller's own
 * description survives only when nothing is refused. `busyLabel` is additive:
 * a refused control is never busy, so in practice it joins a caller's
 * description or stands alone.
 */
function describedByFor({
  callerDescribedBy,
  reason,
  reasonId,
  ownReasonId,
  busyLabelId,
}: Readonly<{
  callerDescribedBy?: string;
  reason?: string;
  reasonId?: string;
  ownReasonId: string;
  busyLabelId?: string;
}>): string | undefined {
  const refusal =
    reasonId ?? (reason === undefined ? callerDescribedBy : ownReasonId);
  return describedByIds(refusal, busyLabelId);
}

/**
 * The sentences that belong to a button but may not live inside it.
 *
 * Anything rendered within a `<button>` joins its accessible name. A
 * description of the wait placed there would rename the control mid-press,
 * which is what holding the label steady prevents. Both sentences are
 * siblings instead. The wrapper is `display: contents` when there is nothing
 * visible to stack, so a button that opts into `busyLabel` lays out as it did
 * before.
 */
function ButtonSentences({
  reason,
  reasonId,
  busyLabel,
  busyLabelId,
  busy,
  children,
}: Readonly<{
  reason?: string;
  reasonId: string;
  busyLabel?: string;
  busyLabelId: string;
  busy: boolean;
  children: ReactNode;
}>) {
  const asLine = useContext(MenuRowsGlyphs) !== null;
  if (reason === undefined && busyLabel === undefined) {
    return children;
  }
  return (
    <span className={reason === undefined ? "btn-shell" : "btn-with-reason"}>
      {children}
      {/* `t-caption` is the supporting line's role: one size and one ink for
          every refusal, and the class atoms.css's dialog rule selects.
          `btn-reason` makes it a tip outside a dialog or a menu. */}
      {reason !== undefined && (
        <span
          id={reasonId}
          className={asLine ? "t-caption" : "t-caption btn-reason"}
        >
          {reason}
        </span>
      )}
      {/* Rendered whether or not the write is out, and emptied rather than
          removed. A description that arrives together with the element holding
          it is often missed. One that is already there and changes is what a
          screen reader on the focused control reads. */}
      {busyLabel !== undefined && (
        <span id={busyLabelId} className="sr-only">
          {busy ? busyLabel : ""}
        </span>
      )}
    </span>
  );
}
