import type { LucideIcon } from "lucide-react";
import { type HTMLAttributes, type ReactNode, useEffect, useRef } from "react";
import type { RecordPickerCandidate } from "../design-system/recordpicker";
import { isISODate } from "../format/datepattern";
import type { Locale } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { type FieldLabel, fieldCheckSentence } from "../lib/problem";
import type { NameOffers } from "./create.offered";

export type CreateFieldOption = { value: string; label: string };

// What a box tells the browser and a phone keyboard about its text, and the
// glyph drawn inside its outline.
type BoxHints = {
  autoComplete?: string;
  inputMode?: HTMLAttributes<HTMLInputElement>["inputMode"];
  icon?: LucideIcon;
};

// A run of consecutive fields that read as one group: a fieldset under its
// legend, or with `fold` a section the reader opens. `key` names the group's
// own refusal beside the fields' refusals, so it is no field's key.
export type FormSection = Readonly<{
  key: string;
  label: MessageKey;
  hint?: MessageKey;
  fold?: true;
  // A rule across the group's fields, checked when the form is sent.
  validate?: (
    values: Record<string, string>,
    rows: FormRows,
  ) => string | undefined;
}>;

// One subfield of a repeatable row (an emails row's `email`, `email_type`):
// a CreateField's controls, minus nesting.
export type SubField = {
  key: string;
  label: MessageKey;
  type?: "text" | "email" | "number" | "date" | "select";
  required?: boolean;
  options?: CreateFieldOption[];
  multiselectEncoding?: "json";
  placeholder?: string;
  maxLength?: number;
} & BoxHints;

export type CreateField = BoxHints & {
  searchTargets?: (q: string) => Promise<RecordPickerCandidate[]>;
  // Names the record a stored id points at, for a picker whose records are on
  // no page the form loaded. `scope` keeps one kind's answers from another's.
  resolveSelected?: Readonly<{
    scope: string;
    read: (id: string) => Promise<RecordPickerCandidate | null>;
  }>;
  // A text field that offers existing records by name. See NameOffers.
  offers?: NameOffers;
  key: string;
  // Static fields carry an i18n `label` key; dynamic fields (custom fields,
  // whose labels are workspace data, not translated) carry a literal
  // `labelText` instead. One of the two is set; the render prefers labelText.
  label?: MessageKey;
  labelText?: string;
  type?:
    | "text"
    | "email"
    // A whole number. Typed as text, with a keyboard of digits only.
    | "number"
    // A number typed as text (an amount, a rate), read by parseTypedDecimal.
    // Never type="number", whose decimal sign is the browser's.
    | "decimal"
    | "date"
    | "select"
    | "multiselect"
    | "repeatable"
    | "textarea";
  required?: boolean;
  options?: CreateFieldOption[];
  // A required select's first pick on a fresh form, when not its first option:
  // the stage of the board column whose Add deal opened it.
  initial?: string;
  // A required select whose few options all stay in view as one segmented row,
  // each word led by its glyph when it has one.
  segments?: Readonly<{ icons?: Record<string, ReactNode> }>;
  // Dates one press fills in, offered over a date field's box.
  presets?: readonly CreateFieldOption[];
  multiselectEncoding?: "json";
  placeholder?: string;
  maxLength?: number;
  requiredWhen?: (values: Record<string, string>) => boolean;
  // Already translated guidance beneath the control.
  hint?: ReactNode;
  // Guidance read from the form's current answers, in place of `hint`.
  hintFor?: (values: Record<string, string>) => ReactNode;
  // A validation refusal blocks Save and is announced through Field.error.
  // The server remains authoritative for uniqueness and cross-record rules.
  validate?: (
    value: string,
    values?: Record<string, string>,
    rows?: FormRows,
  ) => string | undefined;
  // repeatable-only: each row's subfields, the add label, the primary flag's
  // key and (if set) the kind's key.
  rowFields?: SubField[];
  addLabel?: MessageKey;
  // The verb that opens the list's editor, naming the list: "Change Email"
  // reads as one address, where the editor also adds and removes them.
  editLabel?: MessageKey;
  primaryKey?: string;
  // A repeatable field whose value the server stores once: a second row
  // holding it is refused before the form sends.
  rowsUnique?: true;
  typeKey?: string;
  // The kind a new row starts with. It must match the request mapper's own
  // fallback, or an unset row reads differently here than once submitted.
  typeDefault?: string;
  // A heading that holds no value, setting custom fields apart from core ones.
  divider?: boolean;
  // Maps the record's raw value to the input string at prefill (minor units →
  // major); absent, the raw value is stringified.
  toInput?: (raw: unknown) => string;
  // The API field a refusal names when it differs from `key`: an amount typed
  // in major units is sent as amount_minor.
  wireField?: string;
  // A bound a refusal states in the wire's unit, shown in the unit the reader
  // typed: moneyLimit or percentLimit. `sent` is the form as it was sent.
  limit?: (wire: string, sent: Readonly<Record<string, string>>) => string;
  // The group this field is drawn in; see FormSection.
  section?: FormSection;
  // Hidden fields are neither required nor submitted.
  showWhen?: (values: Record<string, string>) => boolean;
  // Recompute dependent choices; clear values no longer valid after a change.
  optionsFor?: (values: Record<string, string>) => CreateFieldOption[];
  // Shown with why it is locked, and never sent.
  readOnly?: Readonly<{ reading: ReactNode; reason: string }>;
  // Changed by a flow of its own, which the form leaves before it opens.
  flow?: Readonly<{ open: () => void; reading?: ReactNode }>;
  // A button under the field that fills it with a suggestion made from the
  // text `source` reads. A suggestion for text since changed is dropped.
  fill?: Readonly<{
    label: MessageKey;
    source: (values: Record<string, string>) => string;
    suggest: (text: string) => Promise<string>;
  }>;
};

/** A field the form shows but never answers: read-only, or changed by its own flow. */
export function answerless(field: CreateField): boolean {
  return Boolean(field.readOnly || field.flow);
}

// Publish after render so server-dependent choices also see seeded answers.
// The callback ref avoids publishing again solely because its identity changed.
export function usePublishedValues(
  values: Record<string, string>,
  publish?: (values: Record<string, string>) => void,
): void {
  const latest = useRef(publish);
  latest.current = publish;
  useEffect(() => {
    latest.current?.(values);
  }, [values]);
}

/** A field's choices right now: the dependent list when it has one. */
export function fieldOptions(
  field: CreateField,
  values: Record<string, string>,
): CreateFieldOption[] {
  return field.optionsFor ? field.optionsFor(values) : (field.options ?? []);
}

/**
 * The fields a form actually shows, given what has been filled in so far.
 *
 * One filter feeding both the render and the required check. A field hidden by
 * `showWhen` is absent from the form in every sense a user can observe.
 */
export function visibleFields(
  fields: CreateField[],
  values: Record<string, string>,
): CreateField[] {
  return fields
    .filter((field) => field.showWhen?.(values) ?? true)
    .map((field) =>
      field.requiredWhen
        ? { ...field, required: field.requiredWhen(values) }
        : field,
    );
}

// Blanks what showWhen hides, so a cleared partner's role is not sent orphaned.
// It blanks rather than drops, since an omitted scalar keeps the stored value
// on edit.
export function submittedValues(
  fields: CreateField[],
  values: Record<string, string>,
): Record<string, string> {
  const shown = new Set(visibleFields(fields, values).map((f) => f.key));
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(values)) {
    const declared = fields.find((f) => f.key === key);
    // A dependent choice the new answers no longer offer is withdrawn too.
    const offered =
      !declared?.optionsFor ||
      value === "" ||
      fieldOptions(declared, values).some((option) => option.value === value);
    out[key] = (declared && !shown.has(key)) || !offered ? "" : value;
  }
  return out;
}

// What a new form starts from: a required select holds its first option.
export function createDefaults(
  fields: readonly CreateField[],
): Record<string, string> {
  const defaults: Record<string, string> = {};
  for (const field of fields) {
    if (field.type === "select" && field.required) {
      const offered = field.options?.some(
        (option) => option.value === field.initial,
      );
      defaults[field.key] = offered
        ? (field.initial ?? "")
        : (field.options?.[0]?.value ?? "");
    }
  }
  return defaults;
}

// Whether a value differs from what a new form starts with.
export function holdsTyping(
  values: Record<string, string>,
  fields: readonly CreateField[],
  rows: FormRows,
): boolean {
  const defaults = createDefaults(fields);
  return (
    Object.values(rows).some((list) => list.length > 0) ||
    Object.entries(values).some(
      ([key, value]) => value.trim() !== "" && value !== defaults[key],
    )
  );
}

// After a save on a form kept open, a value still equal to what was sent
// clears, and one typed since stays. Comparing values rather than a flag holds
// however slow the save is.
export function keepUnsubmitted(
  current: Record<string, string>,
  submitted: Record<string, string>,
  defaults: Record<string, string>,
): Record<string, string> {
  const next = { ...defaults };
  for (const [key, value] of Object.entries(current)) {
    if (value !== "" && value !== submitted[key]) {
      next[key] = value;
    }
  }
  return next;
}

// keepUnsubmitted for row lists: a row still equal to one that was sent
// clears, and a row added or changed since stays.
export function keepUnsubmittedRows(
  current: FormRows,
  submitted: FormRows,
): FormRows {
  const next: FormRows = {};
  for (const [key, list] of Object.entries(current)) {
    const sent = [...(submitted[key] ?? [])];
    const kept = list.filter((row) => {
      const at = sent.findIndex((other) => sameRow(row, other));
      if (at === -1) return true;
      sent.splice(at, 1);
      return false;
    });
    if (kept.length > 0) next[key] = kept;
  }
  return next;
}

function sameRow(row: FormRow, other: FormRow): boolean {
  const keys = new Set([...Object.keys(row), ...Object.keys(other)]);
  return [...keys].every((key) => (row[key] ?? "") === (other[key] ?? ""));
}

// The days a date field can store; the server refuses a day outside them.
export const EARLIEST_DAY = "0001-01-02";
export const LATEST_DAY = "9999-12-30";

/** Why a day cannot be stored, in the words of the server's own refusal. */
export function dayOutOfRange(
  day: string,
  locale: Locale,
  label: FieldLabel,
): string | undefined {
  if (!isISODate(day) || (day >= EARLIEST_DAY && day <= LATEST_DAY)) {
    return undefined;
  }
  return fieldCheckSentence("out_of_range", locale, label, {
    min: EARLIEST_DAY,
    max: LATEST_DAY,
  });
}

/** The kind of box an inline editor draws for a field. */
export function inlineTextKind(
  field: CreateField,
): "text" | "email" | "number" | "date" | "decimal" {
  switch (field.type) {
    case "number":
    case "date":
    case "email":
    case "decimal":
      return field.type;
    default:
      return "text";
  }
}

// The label a top-level field shows: the literal labelText wins; otherwise the
// i18n key. (Subfields are always core, so they keep using t(label) directly.)
export function fieldLabel(
  field: CreateField,
  t: (key: MessageKey) => string,
): string {
  return field.labelText ?? (field.label ? t(field.label) : "");
}

// One repeatable-row field's collected rows, e.g. `{ email: "a@x", email_type:
// "work", is_primary: "true" }`.
export type FormRow = Record<string, string>;

// Repeatable-row values by field key, kept apart from the scalar `values` so a
// scalar-only screen's single-argument create callback keeps working.
export type FormRows = Record<string, FormRow[]>;

export function rowsRequirementMet(
  field: CreateField,
  rows: FormRow[],
): boolean {
  if (!field.required) {
    return true;
  }
  const required = field.rowFields ?? [];
  return rows.some((row) =>
    required.every(
      (sub) => !sub.required || (row[sub.key] ?? "").trim().length > 0,
    ),
  );
}
