// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type MouseEvent,
  type ReactNode,
  useCallback,
  useId,
  useRef,
} from "react";
import { useViewportUnder } from "../lib/viewport";
import { Button } from "./button";
import { describedByIds } from "./describedby";
import { ErrorLine } from "./errorline";
import { FileDropzoneControl } from "./filedropzone";
import { Camera, ChevronDown, Pencil } from "./icons";
import { OverflowMenu } from "./overflowmenu";
import { usePanelEdge } from "./panel";
import "./imageslot.css";

// Mirrors imageslot.css, where the verb drops under the content. The unit test
// fails when the two differ.
const VERB_STACKS_MAX_WIDTH = 640;

/** The words of a slot's Edit menu: the trigger's verb, its full name, and the two items. */
export type ImageSlotVerbs = Readonly<{
  edit: string;
  editLabel: string;
  upload: string;
  remove: string;
}>;

type ImageSlotProps = Readonly<{
  /**
   * `hero` stands the picture over an Edit pill. `compact` stands it small
   * beside `children`, with a plain button at the row's end.
   */
  layout?: "hero" | "compact";
  shape: "wide" | "square" | "round";
  filled: boolean;
  // What the slot holds now, or the record's monogram when it holds nothing.
  preview: ReactNode;
  editable: boolean;
  /** Printed over a hero; the accessible name of a compact slot's group. */
  name: string;
  /** The id of the caller's own sentence about the picture, such as its format. */
  describedBy?: string;
  // The caller's own refusal, which the verb points at while it stands.
  refusalId?: string;
  /** A refusal a compact slot draws under its content and points its verb at. */
  refusal?: string | null;
  emptyLabel: string;
  accept: string;
  verbs: ImageSlotVerbs;
  uploading: boolean;
  removing: boolean;
  onPick: (file: File) => void;
  onRemove: () => void;
  /** What stands beside a compact picture. */
  children?: ReactNode;
}>;

/**
 * One stored picture with the verb that uploads or removes it. Nothing takes a
 * file while a write is out. A drop racing a removal lands in whichever order
 * the two answer.
 */
export function ImageSlot({
  layout = "hero",
  shape,
  filled,
  preview,
  editable,
  name,
  describedBy,
  refusalId,
  refusal,
  emptyLabel,
  accept,
  verbs,
  uploading,
  removing,
  onPick,
  onRemove,
  children,
}: ImageSlotProps) {
  const nameId = useId();
  const inputId = useId();
  const refusalLineId = useId();
  const tile = useRef<HTMLDivElement>(null);
  const busy = uploading || removing;
  const compact = layout === "compact";
  const about = describedByIds(
    describedBy,
    refusal ? refusalLineId : refusalId,
  );
  const control = {
    id: inputId,
    "aria-label": name,
    "aria-describedby": about,
    tabIndex: -1,
    // A press opens the chooser without focusing an input no reader can find.
    onMouseDown: (event: MouseEvent) => event.preventDefault(),
  };
  const choose = () => {
    tile.current?.querySelector<HTMLInputElement>("input[type=file]")?.click();
  };
  // The first upload swaps the button for a menu, and a removal swaps it back.
  const focusHeld = useRef(false);
  const seat = useCallback((node: HTMLDivElement) => {
    if (focusHeld.current) {
      node.querySelector("button")?.focus({ preventScroll: true });
    }
    return () => {
      focusHeld.current = node.contains(document.activeElement);
    };
  }, []);
  const picture = (
    <div ref={tile} className="image-slot-tile" aria-busy={busy || undefined}>
      {editable && (
        // Out of the accessibility tree: the verb is the way in there.
        <div className="image-slot-zone" aria-hidden="true">
          <FileDropzoneControl
            control={control}
            emptyLabel={emptyLabel}
            accept={accept}
            disabled={busy}
            onPick={onPick}
          />
        </div>
      )}
      <div className="image-slot-mark">{preview}</div>
      {compact && editable && (
        <span className="image-slot-veil" aria-hidden="true">
          <Camera />
        </span>
      )}
    </div>
  );
  const menu = (
    <EditMenu
      compact={compact}
      verbs={verbs}
      filled={filled}
      busy={busy}
      describedBy={about}
      onUpload={choose}
      onRemove={onRemove}
    />
  );

  if (compact) {
    return (
      <fieldset
        className={`image-slot image-slot-${shape} image-slot-compact`}
        aria-label={name}
      >
        {picture}
        <div className="image-slot-beside">{children}</div>
        {editable && (
          <div
            key={filled ? "edit" : "upload"}
            ref={seat}
            className="image-slot-verb"
          >
            {filled ? (
              menu
            ) : (
              <Button onClick={choose} pending={busy} aria-describedby={about}>
                {verbs.upload}
              </Button>
            )}
          </div>
        )}
        <div className="image-slot-refusal">
          <ErrorLine id={refusalLineId}>{refusal}</ErrorLine>
        </div>
      </fieldset>
    );
  }
  return (
    <section
      className={`image-slot image-slot-${shape}`}
      aria-labelledby={nameId}
    >
      <span className="t-name image-slot-name" id={nameId}>
        {name}
      </span>
      {picture}
      {editable && menu}
    </section>
  );
}

function EditMenu({
  compact,
  verbs,
  filled,
  busy,
  describedBy,
  onUpload,
  onRemove,
}: Readonly<{
  compact: boolean;
  verbs: ImageSlotVerbs;
  filled: boolean;
  busy: boolean;
  describedBy: string | undefined;
  onUpload: () => void;
  onRemove: () => void;
}>) {
  const card = usePanelEdge();
  const stacked = useViewportUnder(VERB_STACKS_MAX_WIDTH);
  // An open menu prints what describes a row it holds disabled.
  const rowsAbout = busy ? undefined : describedBy;
  const rowEdge = stacked ? "start" : "end";
  return (
    <OverflowMenu
      face={compact ? "button" : "pill"}
      align={compact ? rowEdge : "center"}
      icon={
        compact ? (
          <ChevronDown aria-hidden="true" />
        ) : (
          <Pencil aria-hidden="true" />
        )
      }
      label={verbs.editLabel}
      text={verbs.edit}
      describedBy={describedBy}
      within={card}
      pending={busy}
      glyphs="action"
    >
      <Button
        action="upload"
        onClick={onUpload}
        aria-describedby={rowsAbout}
        disabled={busy}
      >
        {verbs.upload}
      </Button>
      {filled && (
        <Button
          action="remove"
          onClick={onRemove}
          aria-describedby={rowsAbout}
          disabled={busy}
        >
          {verbs.remove}
        </Button>
      )}
    </OverflowMenu>
  );
}
