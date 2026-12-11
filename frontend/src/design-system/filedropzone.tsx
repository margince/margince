// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type DragEvent,
  type ReactNode,
  useEffect,
  useId,
  useState,
} from "react";
import { Field, type FieldControl } from "./atoms";
import { describedByIds } from "./describedby";
import "./filedropzone.css";
import type { Glyph } from "./materialsymbols";

// FileDropzone: choosing a file, by drop AND by click, from one control.
//
// Both, not one. Dropping is what a reader reaches for with a document already
// in front of them; clicking is what works from a keyboard, from a phone, and
// from a screen reader. A drop zone with no real input behind it is a box that
// silently excludes everyone not holding a mouse, which is the usual way this
// pattern ships.
//
// So there is exactly ONE control here: a transparent file input stretched
// across the whole area (see filedropzone.css). A click anywhere lands on the
// input itself, with no handler forwarding it and nothing to keep in sync; the
// drag handlers sit on that same input rather than on the box around it, so
// nothing in this component is interactive except the control that owns the
// value. Everything else — the border, the state text — is inert chrome.

/**
 * A labelled control for picking one file — the ordinary way in.
 *
 * `onPick` fires only with a file — an empty selection (the picker opened and
 * cancelled, a drop carrying no files) leaves the current choice alone, because
 * cancelling a picker is not the same act as clearing a field, and a caller
 * that could not tell them apart would discard a file the reader already chose.
 *
 * A caller that needs its OWN `Field` — because it renders more inside it than
 * the zone, a list of what is already filed, say — takes `FileDropzoneControl`
 * instead and passes the control props down. Nesting this inside another `Field`
 * would label the same input twice.
 */
export function FileDropzone({
  label,
  hint,
  emptyLabel,
  file,
  onPick,
  multiple,
  files,
  accept,
  disabled,
  pasteable,
}: Readonly<{
  label: string;
  hint?: string;
  // What the zone says before anything is chosen. The caller owns it because
  // only the caller knows what kind of file it is asking for.
  emptyLabel: string;
  file?: File;
  onPick: (file: File) => void;
  // Opt-in, because taking several files is a decision about what the SCREEN
  // does with them, not about the control. A caller that has one slot to fill
  // leaves this off and keeps the single-file behaviour unchanged.
  multiple?: boolean;
  // What is held when `multiple` is set. The zone names them instead of the
  // single `file`.
  files?: readonly File[];
  // The picker's own filter, as the `accept` attribute takes it. A drop is not
  // filtered by it — the browser applies it to the picker only — so a caller
  // that can only read some types still checks what it was handed.
  accept?: string;
  // Takes no file, by click or by drop: for a form whose write is out.
  disabled?: boolean;
  // Also takes a file pasted anywhere on the page while the zone is shown.
  pasteable?: boolean;
}>) {
  return (
    <Field label={label} hint={hint}>
      {(control) => (
        <FileDropzoneControl
          control={control}
          emptyLabel={emptyLabel}
          file={file}
          onPick={onPick}
          multiple={multiple}
          files={files}
          accept={accept}
          disabled={disabled}
          pasteable={pasteable}
        />
      )}
    </Field>
  );
}

/**
 * The zone alone, for a caller that owns the `Field` around it.
 *
 * `control` is whatever that `Field` handed its child — the id, the required
 * flag and the hint association. Passing it through is what keeps ONE label on
 * ONE input when the caller renders other things beside the zone.
 */
export function FileDropzoneControl({
  control,
  emptyLabel,
  file,
  onPick,
  multiple,
  files,
  accept,
  disabled,
  pasteable,
  icon: Icon,
  choose,
  hint,
}: Readonly<{
  control: FieldControl;
  emptyLabel: string;
  file?: File;
  onPick: (file: File) => void;
  multiple?: boolean;
  files?: readonly File[];
  accept?: string;
  disabled?: boolean;
  // A mark above the prompt, for a zone tall enough to stand as a panel.
  icon?: Glyph;
  pasteable?: boolean;
  /** The words after the prompt that say a press opens the picker, drawn in
   *  link ink while nothing is chosen. The input is the control, so they are not. */
  choose?: string;
  /** What the zone takes, drawn inside it under the prompt and read as the input's description. */
  hint?: ReactNode;
}>) {
  const [over, setOver] = useState(false);
  const hintId = useId();
  const describedBy = describedByIds(
    control["aria-describedby"],
    hint ? hintId : undefined,
  );

  // Every dropped file when the caller asked for several, the first when it
  // did not. A drop carries a FileList whatever the input's `multiple` says,
  // so a single-file caller must still be handed exactly one — the browser
  // does not enforce that for us.
  const take = (chosen: FileList | null) => {
    if (!chosen || disabled) {
      return;
    }
    if (multiple) {
      for (const one of chosen) {
        onPick(one);
      }
      return;
    }
    const first = chosen[0];
    if (first) {
      onPick(first);
    }
  };

  // A paste carrying a file is the screenshot a reader just took. It is heard
  // on the whole page, because nothing focuses a file input to paste into it.
  // A paste of text carries no file and goes on to the field it was meant for.
  useEffect(() => {
    if (!pasteable || disabled) {
      return;
    }
    const onPaste = (event: ClipboardEvent) => {
      const pasted = event.clipboardData?.files;
      if (!pasted || pasted.length === 0) {
        return;
      }
      event.preventDefault();
      take(pasted);
    };
    document.addEventListener("paste", onPaste);
    return () => document.removeEventListener("paste", onPaste);
  });

  // What the live region says. With several files the NAMES are what a reader
  // needs — a bare count cannot tell them they dropped nine of the ten they
  // meant to.
  const chosenLabel = multiple
    ? (files ?? []).map((one) => one.name).join(", ")
    : (file?.name ?? "");

  return (
    // An inert div. The zone is not a second label and not a widget: the
    // input stretched across it is the only control here, and `Field` has
    // already labelled that input by id. A <label> wrapper would name the
    // input a SECOND time and fold the chosen filename into its accessible
    // name, so the control would announce as "File order_form.txt" — the
    // value baked into the name, changing every time a file is picked.
    <div
      className={["fdz", Icon && "fdz-panel", over && "dragover"]
        .filter(Boolean)
        .join(" ")}
    >
      <input
        {...control}
        aria-describedby={describedBy}
        type="file"
        className="fdz-input"
        // Cleared after every pick. A browser fires no change event when
        // the SAME path is chosen again, and choosing it again is the
        // natural next move after a caller clears the field — which is
        // exactly what the add-document dialog does when an upload half
        // fails. Without this the second pick is silently inert.
        multiple={multiple}
        accept={accept}
        disabled={disabled}
        onChange={(event) => {
          const chosen = event.target.files;
          take(chosen);
          event.target.value = "";
        }}
        // The drag handlers live on the INPUT, which covers the whole zone,
        // so they need no role invented for them and the drop lands on the
        // control that owns the value.
        onDragOver={(event: DragEvent<HTMLInputElement>) => {
          // Without this the browser navigates to the dropped file, which
          // loses both the file and the form the reader had filled in.
          event.preventDefault();
          setOver(!disabled);
        }}
        onDragLeave={() => setOver(false)}
        onDrop={(event: DragEvent<HTMLInputElement>) => {
          event.preventDefault();
          setOver(false);
          take(event.dataTransfer.files);
        }}
      />
      {Icon && (
        <span className="fdz-icon" aria-hidden="true">
          <Icon size={24} />
        </span>
      )}
      {/* A live region, and it has to be: the input's value is cleared
              after every pick (see above), so the control itself announces "no
              file chosen" whatever is actually held. This text is the only
              place the choice is stated, so it must reach a screen reader — and
              as a status rather than as part of the control's name, which would
              rename the control on every pick. `polite` because a file the
              reader just chose is a confirmation, not an interruption. */}
      <span className="fdz-text">
        <span>
          <span
            aria-live="polite"
            className={chosenLabel ? "fdz-label chosen" : "fdz-label"}
          >
            {chosenLabel || emptyLabel}
          </span>
          {choose && !chosenLabel && (
            <span className="fdz-choose" aria-hidden="true">
              {" "}
              {choose}
            </span>
          )}
        </span>
        {hint && (
          <span id={hintId} className="fdz-hint">
            {hint}
          </span>
        )}
      </span>
    </div>
  );
}
