// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type MouseEvent, type ReactNode, useId, useRef } from "react";
import { ChevronDown, Pencil } from "./icons";
import "./editablevalue.css";

// A press on one of these inside a link value keeps its own action.
const PRESSABLE =
  "a[href], button, input, select, textarea, summary, [tabindex]";

export type EditableValueProps = Readonly<{
  /** The value as the record reads it. */
  children?: ReactNode;
  /** The verb, translated ("Change Industry"): the bubble's name. */
  editLabel: string;
  /** Opens the editor. */
  onEdit: () => void;
  /**
   * A save elsewhere on the record holds this value: the button goes and its
   * room stays, so the row keeps its height. A value the reader may never
   * change is plain text, not this.
   */
  paused?: boolean;
  /** Shown in the pill while `children` is empty ("Add industry"). */
  placeholder?: ReactNode;
  /**
   * The value is itself a link (an address, a number, a profile).
   * The link keeps its action; the padding and the bubble open the editor.
   */
  choice?: boolean;
  link?: boolean;
  testId?: string;
}>;

function isBlank(node: ReactNode): boolean {
  return node === undefined || node === null || node === false || node === "";
}

export function EditableValue({
  children,
  editLabel,
  onEdit,
  paused = false,
  placeholder,
  choice = false,
  link = false,
  testId,
}: EditableValueProps) {
  const verbId = useId();
  const faceId = useId();
  const edit = useRef<HTMLButtonElement>(null);
  const face = (
    <span id={faceId} className="editable-value-face">
      {isBlank(children) ? (
        <span className="editable-value-placeholder">{placeholder}</span>
      ) : (
        children
      )}
    </span>
  );
  const bubble = (
    <span className="editable-value-bubble" aria-hidden="true">
      {!paused && <EditGlyph choice={choice} />}
    </span>
  );
  const wrapper = link
    ? "editable-value editable-value-link"
    : "editable-value";
  const button = link ? "editable-value-edit" : "editable-value-press";
  if (paused) {
    return (
      <span className={`${wrapper} editable-value-paused`} data-testid={testId}>
        {link ? face : null}
        <span className={button}>
          {link ? null : face}
          {bubble}
        </span>
      </span>
    );
  }
  const openEditor = () => {
    if (selectingText(edit.current)) return;
    // The dialog gives focus back to its opener, so the opener must hold it.
    edit.current?.focus();
    onEdit();
  };
  const pressPadding = (event: MouseEvent<HTMLElement>) => {
    const hit =
      event.target instanceof Element ? event.target.closest(PRESSABLE) : null;
    if (hit && event.currentTarget.contains(hit)) return;
    openEditor();
  };
  // The button keeps its slot in both modes. A first value that makes a link
  // then keeps the element the dialog hands focus back to.
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: a pointer shortcut to the edit button inside, which is the keyboard's way in
    // biome-ignore lint/a11y/useKeyWithClickEvents: the edit button inside is the keyboard's way in; a key here would land on the link first
    <span className={wrapper} data-testid={testId} onClick={pressPadding}>
      {link ? face : null}
      <button
        ref={edit}
        type="button"
        className={button}
        // Outside a link the verb and the value both name it, so the words a
        // reader sees are words a voice command can say.
        aria-label={link ? editLabel : undefined}
        aria-labelledby={link ? undefined : `${verbId} ${faceId}`}
        aria-haspopup="dialog"
        onClick={openEditor}
      >
        {link ? null : (
          <span id={verbId} className="sr-only">
            {editLabel}
          </span>
        )}
        {link ? null : face}
        {bubble}
      </button>
    </span>
  );
}

function selectingText(button: HTMLButtonElement | null) {
  const selection = window.getSelection();
  return (
    selection &&
    !selection.isCollapsed &&
    button?.contains(selection.anchorNode)
  );
}

function EditGlyph({ choice }: Readonly<{ choice?: boolean }>) {
  return choice ? <ChevronDown /> : <Pencil />;
}
