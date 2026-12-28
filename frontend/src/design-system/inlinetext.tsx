import type { ReactNode } from "react";
import { useLocale, useT } from "../i18n";
import { emailFault } from "../lib/emailshape";
import { Textarea, TextInput } from "./atoms";
import { DateInput, isoOrBlank } from "./dateinput";
import { EditableValue } from "./editablevalue";
import {
  type FieldEditControl,
  FieldEditDialog,
  useFieldEditor,
} from "./fieldeditdialog";
import "./inlinechoice.css";
import { ReadOnlyValue } from "./readonlyvalue";

// The field for a reader who cannot edit it. `placeholder` is written for
// someone about to press it ("Add legal name"), so it never stands in here.
// A suggested value does, muted, then `emptyText`, and failing that `field.unset`.
function ReadOnlyText({
  value,
  display,
  suggested,
  emptyText,
  readOnlyReason,
}: Readonly<{
  value: string;
  display?: string;
  suggested?: string;
  emptyText?: string;
  readOnlyReason?: string;
}>) {
  const t = useT();
  return (
    <ReadOnlyValue
      className={
        !value && suggested ? "inlinetext inlinetext-suggested" : "inlinetext"
      }
      reason={readOnlyReason}
    >
      {(value && display) ||
        value ||
        suggested ||
        emptyText ||
        t("field.unset")}
    </ReadOnlyValue>
  );
}

// "number" is a whole number; "decimal" may carry a decimal sign, which the
// reader chooses rather than the browser. Both are typed as text.
type TextKind = "text" | "email" | "number" | "date" | "decimal";

/** The one control a text field's edit dialog holds. */
export function InlineTextControl({
  field,
  multiline,
  type,
  maxLength,
  suggested,
}: Readonly<{
  field: FieldEditControl;
  multiline?: boolean;
  type?: TextKind;
  maxLength?: number;
  suggested?: string;
}>) {
  const { control, draft, setDraft, saving } = field;
  if (multiline) {
    return (
      <Textarea
        {...control}
        value={draft}
        maxLength={maxLength}
        placeholder={suggested}
        readOnly={saving}
        aria-busy={saving || undefined}
        onChange={(event) => setDraft(event.target.value)}
      />
    );
  }
  if (type === "date") {
    return (
      <DateInput
        {...control}
        value={isoOrBlank(draft)}
        readOnly={saving}
        onChange={(event) => setDraft(event.target.value)}
      />
    );
  }
  // A number is typed as text, because the edit form sets noValidate. A number
  // box hands over "" for text it cannot read, which would save as no value.
  const numeric = type === "decimal" || type === "number";
  return (
    <TextInput
      {...control}
      type={numeric ? "text" : type}
      inputMode={
        type === "number" ? "numeric" : numeric ? "decimal" : undefined
      }
      value={draft}
      maxLength={maxLength}
      placeholder={suggested}
      // Not `disabled`: that drops the field from the tab order mid-save.
      readOnly={saving}
      aria-busy={saving || undefined}
      onChange={(event) => setDraft(event.target.value)}
    />
  );
}

const asLine = (draft: string) => draft.trim();

export function InlineText({
  label,
  value,
  display,
  link,
  placeholder,
  suggested,
  emptyText,
  maxLength,
  multiline,
  type,
  frame,
  onEditingChange,
  onDirtyChange,
  canEdit,
  paused = false,
  readOnlyReason,
  onSave,
}: Readonly<{
  label: string;
  value: string;
  // The resting reading of `value` when it is not the text the editor edits:
  // a currency in its own code over the bare major-unit amount.
  display?: string;
  // The value drawn as something to follow (an address, a profile). It keeps
  // its own action; the pill's padding and the bubble open the editor.
  link?: ReactNode;
  placeholder: string;
  // A value the record carries elsewhere (a contact's title at their employer),
  // shown muted until one is written here, since "Unset" would deny it.
  suggested?: string;
  // Why the field is empty, for a reader who cannot fill it ("Not on their
  // website"). Absent, an empty field reads "Unset".
  emptyText?: string;
  maxLength?: number;
  type?: TextKind;
  // Holds the resting value in the element its text belongs to, such as a
  // record's h1.
  frame?: (resting: ReactNode) => ReactNode;
  // A paragraph: Enter is a newline, Cmd/Ctrl+Enter saves, and the text is
  // stored as typed rather than trimmed.
  multiline?: boolean;
  // Fires as the editor opens and closes, so a caller can pin the record
  // version the edit started from.
  onEditingChange?: (editing: boolean) => void;
  onDirtyChange?: (dirty: boolean) => void;
  canEdit: boolean;
  // A save elsewhere on the record holds this field; see `EditableValue`.
  paused?: boolean;
  readOnlyReason?: string;
  // Resolves once stored; a throw is the refusal, read by `problemMessageOf`.
  onSave: (next: string) => Promise<void>;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const { open, editing } = useFieldEditor(canEdit && !paused, onEditingChange);
  const held = frame ?? ((resting: ReactNode) => resting);
  const linked = Boolean(link);
  const reading = linked
    ? link
    : (value && display) ||
      value ||
      (suggested && <span className="inlinetext-suggested">{suggested}</span>);
  return (
    <>
      {held(
        canEdit ? (
          <EditableValue
            editLabel={t("inlineChoice.change", { field: label })}
            placeholder={linked ? undefined : placeholder}
            link={linked}
            paused={paused}
            onEdit={() => editing(true)}
          >
            {reading}
          </EditableValue>
        ) : linked ? (
          link
        ) : (
          <ReadOnlyText
            value={value}
            display={display}
            suggested={suggested}
            emptyText={emptyText}
            readOnlyReason={readOnlyReason}
          />
        ),
      )}
      <FieldEditDialog
        open={open}
        label={label}
        value={value}
        settle={multiline ? undefined : asLine}
        check={
          type === "email"
            ? (next) => emailFault(next, locale, label)
            : undefined
        }
        onClose={() => editing(false)}
        onSave={onSave}
        onDirtyChange={onDirtyChange}
      >
        {(field) => (
          <InlineTextControl
            field={field}
            multiline={multiline}
            type={type}
            maxLength={maxLength}
            suggested={suggested}
          />
        )}
      </FieldEditDialog>
    </>
  );
}
