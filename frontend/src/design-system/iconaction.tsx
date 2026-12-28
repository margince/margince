// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type MouseEvent, type ReactNode, useId } from "react";
import { foldForMatch } from "../format/collate";
import { ActionGlyph, type ActionKey } from "./actionicons";
import { AppLink } from "./applink";
import { Button } from "./atoms";
import { OffsiteLink } from "./offsitelink";
import { type TipSide, useTooltip } from "./tooltip";
import "./iconaction.css";

type IconActionFace = {
  /** The verb, translated. Spoken as the name and shown as the tip. */
  label: string;
  /**
   * One short word drawn under the glyph in a record's verb bar, where the
   * tile has no room for `label`; `label` stays the name. Hidden elsewhere.
   */
  word?: string;
  /**
   * What the verb DOES, where the word alone cannot say it.
   *
   * A glyph verb answers "what is this" with its label and stops there. Some
   * verbs need a second sentence — a pin is a personal ordering preference that
   * holds until it is undone, and none of that is in the word "Pin".
   *
   * It joins the TIP and becomes the accessible DESCRIPTION, never part of the
   * name: a control list that read "Pin to the top of your own worklist, only
   * you see it…" once per row would be worse than the bare word. Omitted, the
   * control is exactly what it was.
   */
  hint?: string;
  /** The id of text already on the page that says what the verb acts on, as a row's subject. */
  describedBy?: string;
  variant?: "primary" | "ghost" | "danger";
  /** A glyph inside a line of text: the square keeps its target and takes one line box. */
  inline?: boolean;
  /** Passed through, for a control a test already reaches by its own handle. */
  testId?: string;
  /** Where the tooltip hangs; above unless a line under the glyph has room for it. */
  tipSide?: TipSide;
};

type IconActionPress = {
  href?: undefined;
  /** Why this verb is unavailable; refuses the press, as on `Button`, and shows in the tip alone. */
  reason?: string;
  /**
   * The id of a sentence ALREADY on the page saying why — for a surface where
   * one fact refuses several verbs, as `Button.reasonId` is for.
   */
  reasonId?: string;
  /**
   * The sentence `reasonId` names, shown in the tip beside the glyph. The
   * description keeps pointing at the page's copy, so it is heard once.
   */
  reasonTip?: string;
  /**
   * A precondition this verb is waiting on, with no sentence to go with it —
   * the third refusal `Button` already draws and the one a glyph most often
   * needs: a row's quiet verbs held while the write its primary started is out.
   * `pending` would be the wrong spelling of that (it claims a write THIS
   * control started) and `reason` the wrong one too (it owes the reader a
   * sentence, and the fact here is simply "not yet").
   */
  disabled?: boolean;
  pending?: boolean;
  /**
   * For a glyph that SETS rather than does — a switch over a region, a filter
   * left on. Drawn as `aria-pressed`, which is what tells a reader a control
   * they have used from one they have not: two states of one switch look
   * identical otherwise, and a glyph has no label to carry the difference.
   * Omitted on a verb, where "pressed" would claim a state the control has not
   * got.
   */
  pressed?: boolean;
  /**
   * For a glyph that OPENS a region rather than setting a state — the
   * derivation under a report. Drawn as `aria-expanded` with `aria-controls`
   * naming the region, which is what tells a reader both that something
   * appeared and where; `pressed` would claim a setting that stays on.
   */
  disclosure?: Readonly<{ expanded: boolean; controls: string }>;
  /** For a glyph whose press opens a dialog, so a reader hears that first. */
  opensDialog?: boolean;
  /** The `aria-keyshortcuts` of a key that does what the press does; absent while that key does nothing. */
  keyShortcuts?: string;
  onClick?: () => void;
};

// A verb in `ACTION_ICONS` names its key, so it draws the glyph its menu row
// draws. `icon` is for a glyph that is no verb of the table.
type IconActionGlyph =
  | {
      /** The glyph, `aria-hidden`: the label is what names this control. */
      icon: ReactNode;
      action?: undefined;
    }
  | { action: ActionKey; icon?: undefined };

// A refused link is no link, so a refusal is drawn by the press form instead.
type IconActionLink = {
  /** Where the glyph goes (a `tel:`), drawn as a link with the same square. */
  href: string;
  /** Another site (a messenger's chat), opened in a new tab by `OffsiteLink`. */
  offsite?: boolean;
  /** Runs beside the navigation, never instead of it. */
  onClick?: (event: MouseEvent<HTMLAnchorElement>) => void;
} & { [Key in Exclude<keyof IconActionPress, "href" | "onClick">]?: never };

/**
 * A verb whose glyph is its whole label: one `label` is its `aria-label` and its tooltip.
 * The handlers sit on a wrapping span, so a caller's ref and pointer events stay out of `Button`'s props.
 */
export function IconAction(
  props: Readonly<
    IconActionFace & IconActionGlyph & (IconActionPress | IconActionLink)
  >,
) {
  const { label, hint, inline, word } = props;
  const hintId = useId();
  const ownReasonId = useId();
  const refusal = refusalWords(props);
  const { ref, trigger, tip } = useTooltip<HTMLSpanElement>(
    tipText(label, refusal.tip ?? hint),
    props.tipSide,
  );
  // Not through a local: the dialog census follows `props.icon` to where it
  // renders, and loses a prop handed on through a computed local.
  const face = (
    <>
      {props.action === undefined ? (
        props.icon
      ) : (
        <ActionGlyph action={props.action} />
      )}
      {word && (
        <span className="verb-word" aria-hidden="true">
          {word}
        </span>
      )}
    </>
  );
  const describedBy =
    hint === undefined ? props.describedBy : withId(props.describedBy, hintId);
  return (
    <span
      className={inline ? "icon-action icon-action-inline" : "icon-action"}
      ref={ref}
      {...trigger}
    >
      {props.href === undefined ? (
        <Button
          iconOnly
          variant={props.variant}
          reasonId={refusal.own === undefined ? props.reasonId : ownReasonId}
          disabled={props.disabled}
          pending={props.pending}
          aria-label={verbName(word, label)}
          aria-describedby={describedBy}
          aria-pressed={props.pressed}
          aria-expanded={props.disclosure?.expanded}
          aria-controls={props.disclosure?.controls}
          aria-haspopup={props.opensDialog ? "dialog" : undefined}
          aria-keyshortcuts={props.keyShortcuts}
          data-testid={props.testId}
          onClick={props.onClick}
        >
          {face}
        </Button>
      ) : props.offsite ? (
        <OffsiteLink
          className={`btn btn-${props.variant ?? "ghost"} btn-icon`}
          href={props.href}
          onClick={props.onClick}
          label={verbName(word, label)}
          aria-describedby={describedBy}
          data-testid={props.testId}
        >
          {face}
        </OffsiteLink>
      ) : (
        <AppLink
          className={`btn btn-${props.variant ?? "ghost"} btn-icon`}
          href={props.href}
          onClick={props.onClick}
          aria-label={verbName(word, label)}
          aria-describedby={describedBy}
          data-testid={props.testId}
        >
          {face}
        </AppLink>
      )}
      {tip}
      <SpokenSentence id={hintId} text={hint} />
      <SpokenSentence id={ownReasonId} text={refusal.own} />
    </span>
  );
}

// A sentence the page already carries is pointed at, never spoken twice.
function refusalWords({
  reason,
  reasonId,
  reasonTip,
}: Readonly<
  Pick<IconActionPress, "reason" | "reasonId" | "reasonTip">
>): Readonly<{ own: string | undefined; tip: string | undefined }> {
  return reasonId === undefined
    ? { own: reason, tip: reason }
    : { own: undefined, tip: reasonTip };
}

// Hidden from sight because the tip already shows it, unclipped by the panel.
function SpokenSentence({
  id,
  text,
}: Readonly<{ id: string; text: string | undefined }>) {
  return text === undefined ? null : (
    <span id={id} className="sr-only">
      {text}
    </span>
  );
}

/**
 * What a verb's hover shows: its name, then the one sentence beside it. A
 * worded verb whose hover is its `title` uses it for the same text.
 */
export function tipText(label: string, sentence?: string): string {
  return sentence ? `${label}. ${sentence}` : label;
}

/**
 * The name of a verb that shows `word` under its glyph. A speech user says
 * the word they see. A name that does not hold it as whole words starts with
 * it, since "Meetings" does not answer to "Meet".
 */
export function verbName(word: string | undefined, label: string): string {
  if (!word) {
    return label;
  }
  const shown = wordsOf(word);
  const named = wordsOf(label);
  const holds = named.some(
    (_, at) => named.slice(at, at + shown.length).join(" ") === shown.join(" "),
  );
  return holds ? label : `${word}, ${label}`;
}

function wordsOf(text: string): string[] {
  return foldForMatch(text)
    .split(/[^\p{L}\p{N}]+/u)
    .filter(Boolean);
}

/**
 * A verb's short tile word with its full name for a screen reader. It serves a
 * verb drawn as a plain `Button` or a popover face in the record verb bar.
 * The word shows only inside that bar.
 */
export function VerbWord({
  word,
  label,
}: Readonly<{ word: string; label: string }>) {
  return (
    <>
      <span className="verb-word" aria-hidden="true">
        {word}
      </span>
      <span className="sr-only">{verbName(word, label)}</span>
    </>
  );
}

function withId(first: string | undefined, second: string): string {
  return first === undefined ? second : `${first} ${second}`;
}
