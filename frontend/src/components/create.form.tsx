import {
  type FormEvent,
  type ReactNode,
  useEffect,
  useId,
  useState,
} from "react";
import { Button } from "../design-system/atoms";
import { refuseUnreadableField } from "../design-system/formvalidity";
import { useSinglePress } from "../design-system/presslatch";
import { WriteRefused } from "../design-system/querystates";
import { RecordFormDialog } from "../design-system/recordformdialog";
import { useFieldFaults } from "../design-system/savepage";
import { type Locale, useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { emailFault } from "../lib/emailshape";
import { fieldCheckSentence } from "../lib/problem";
import { navigate, type Route } from "../lib/router";
import {
  answerless,
  type CreateField,
  dayOutOfRange,
  type FormRow,
  type FormRows,
  fieldLabel,
  holdsTyping,
  rowsRequirementMet,
  submittedValues,
  visibleFields,
} from "./create.fields";
import { usePrefilledPick } from "./create.offered";
import {
  FieldRow,
  foldsHolding,
  refusalTitle,
  SectionRuns,
  sectionFaults,
  withFold,
} from "./create.sections";
import { repeatedRowValue } from "./createrows";
import "./create.css";

// A submit button's resting and busy labels travel as one pair, so an edit
// can never announce "Creating…" while it saves.
export const SUBMIT_COPY = {
  create: { label: "create.save", busy: "create.saving" },
  save: { label: "record.save", busy: "common.saving" },
} as const satisfies Record<string, { label: MessageKey; busy: MessageKey }>;

export type SubmitIntent = keyof typeof SUBMIT_COPY;

function repeatedRowRefusal(
  field: CreateField,
  rows: readonly FormRow[],
  t: ReturnType<typeof useT>,
): string | undefined {
  const valueKey = field.rowFields?.[0]?.key;
  const value = valueKey ? repeatedRowValue(rows, valueKey) : undefined;
  return value === undefined ? undefined : t("field.rowRepeated", { value });
}

// Fields, error and Cancel/Save, shared by create and edit: only the values'
// origin and the submit intent differ, and those stay with each modal's owner.
export function RecordFormBody({
  fields,
  values,
  setValues,
  rows,
  setRows,
  pending,
  error,
  fieldRefusals,
  refusedRows,
  refusedAt,
  existing,
  resolveExisting,
  existingLink,
  existingAt,
  notice,
  header,
  recordNoun,
  onSubmit,
  onClose,
  intent,
  submitLabel,
  another,
  dialog,
  resetToken = 0,
  answerlessRow,
  unsaved,
}: Readonly<{
  fields: CreateField[];
  values: Record<string, string>;
  setValues: (next: Record<string, string>) => void;
  rows: FormRows;
  setRows: (next: FormRows) => void;
  pending: boolean;
  error: string | null;
  // What the server refused per field, shown beside the field it names.
  fieldRefusals?: ReadonlyMap<string, string>;
  // The one row of a row list the server refused, by field key.
  refusedRows?: ReadonlyMap<string, number>;
  // When the submit the server refused was sent; each new one moves focus.
  refusedAt?: number;
  // A duplicate (409)'s collided record and the screen's route to it: both
  // present, the "view existing" link renders under the error.
  existing?: { id: string; code: string } | null;
  resolveExisting?: (code: string, id: string) => Route;
  // The way to the collided record, drawn under the field `existingAt` in
  // place of the foot's "view existing". `existingAt` is set only with it.
  existingLink?: (existing: { id: string; code: string }) => ReactNode;
  existingAt?: string;
  // The singular name of the record a create makes; a refusal is titled with it.
  recordNoun?: MessageKey;
  // A refusal the screen answers with its own verbs, drawn in place of the
  // error line and the "view existing" link.
  notice?: ReactNode;
  // Drawn first in the form, from its live answers.
  header?: (values: Record<string, string>, rows: FormRows) => ReactNode;
  onSubmit: (
    values: Record<string, string>,
    rows?: FormRows,
    submit?: Readonly<{ another: boolean }>,
  ) => void;
  onClose: () => void;
  intent: SubmitIntent;
  // The primary verb's own words, in place of the intent's.
  submitLabel?: MessageKey;
  // A second verb that saves and keeps the form for the next record.
  another?: Readonly<{ label: MessageKey }>;
  dialog?: { open: boolean; title: string };
  // Bumped when a save empties the form for the next record.
  resetToken?: number;
  // A read-only or flow field's row. Only an edit has them, so a create form never loads them.
  answerlessRow?: (field: CreateField) => ReactNode;
  // Whether a close asks first. Left out, any keystroke since the opening counts.
  unsaved?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const formId = useId();

  // Laid over the reader's values where the form shows and sends them. Other
  // fields write from the reader's own, so the box stays untouched until used.
  const prefilled = usePrefilledPick(fields, values, rows);
  const answers = { ...values, ...prefilled };
  // A field its showWhen hides neither renders nor counts as missing.
  const shown = visibleFields(fields, values);
  // A write must not bring back an answer to a question withdrawn in between.
  // Otherwise the first partner's claim would carry onto a second one named
  // after it.
  const [edited, setEdited] = useState(false);
  const [editedOpen, setEditedOpen] = useState(dialog?.open);
  // The fields the reader has emptied or tried to save empty: each says it is
  // required. Save stays enabled, so its press is what explains a gap.
  const [touched, setTouched] = useState<ReadonlySet<string>>(new Set());
  // The server's refusals, each on its field until that field is edited.
  const [faults, faultsRoot] = useFieldFaults();
  // A fold opens for a refusal inside it, so focus can reach the field.
  const [openFolds, setOpenFolds] = useState<ReadonlySet<string>>(new Set());
  const showFaults = (next: ReadonlyMap<string, string>) => {
    setOpenFolds(new Set([...openFolds, ...foldsHolding(next.keys(), fields)]));
    faults.show(next);
  };
  const [refusalShown, setRefusalShown] = useState<number>();
  if (refusedAt !== refusalShown) {
    setRefusalShown(refusedAt);
    showFaults(
      refusedAt === undefined ? new Map() : (fieldRefusals ?? new Map()),
    );
  }
  // Each opening starts unchanged; a close that is not a save asks only after an edit.
  if (dialog && dialog.open !== editedOpen) {
    setEditedOpen(dialog.open);
    setEdited(false);
    setTouched(new Set());
    setOpenFolds(new Set());
    faults.show(new Map());
  }
  // The next record starts unchanged too, but for words typed while the save was out.
  const [resetSeen, setResetSeen] = useState(resetToken);
  if (resetToken !== resetSeen) {
    setResetSeen(resetToken);
    setEdited(holdsTyping(values, fields, rows));
    setTouched(new Set());
    faults.show(new Map());
  }
  const editedField = (key: string) => {
    faults.edited(key);
    const section = fields.find((field) => field.key === key)?.section;
    if (section) faults.edited(section.key);
  };
  const setVisibleValues = (next: Record<string, string>) => {
    const changed = Object.keys(next).filter(
      (key) => next[key] !== values[key],
    );
    setEdited(true);
    setTouched(new Set([...touched, ...changed]));
    for (const key of changed) editedField(key);
    setValues(submittedValues(fields, next));
  };
  const missing = missingFields(shown, values, rows);
  const requiredMissing = missing.length > 0;
  const checked = shown.flatMap((field) => {
    if (answerless(field)) return [];
    const rowsRefusal = field.rowsUnique
      ? repeatedRowRefusal(field, rows[field.key] ?? [], t)
      : undefined;
    const validated = rowsRefusal
      ? undefined
      : field.validate?.(values[field.key] ?? "", values, rows);
    const refusal =
      rowsRefusal ??
      validated ??
      ownCheck(field, values[field.key] ?? "", touched, locale, t);
    return refusal
      ? [{ key: field.key, refusal, fromValidate: validated !== undefined }]
      : [];
  });
  const refusals = new Map(checked.map((c) => [c.key, c.refusal] as const));
  // An empty field keeps quiet until the reader changes something or tries to
  // save. A value already there, or a rule across fields, is said at once or
  // once any field is filled.
  const said = (key: string) => {
    const entry = checked.find((c) => c.key === key);
    const empty = !(values[key] ?? "").trim();
    const hidden = entry?.fromValidate === true && !edited && empty;
    return (hidden ? undefined : refusals.get(key)) ?? faults.of(key);
  };
  // A row the server named is marked only while its refusal is the one said.
  const refusedRow = (key: string) =>
    said(key) === refusals.get(key) ? undefined : refusedRows?.get(key);
  // A refusal lands at the foot of a long stack, out of sight of a pinned Save.
  useEffect(() => {
    if (error) {
      const last = document.getElementById(formId)?.lastElementChild;
      last?.scrollIntoView?.({ block: "nearest" });
    }
  }, [error, formId]);

  // The emptied form is for the next record, so typing starts in its first box.
  useEffect(() => {
    if (resetToken > 0) {
      document
        .getElementById(formId)
        ?.querySelector<HTMLElement>(
          "input:not([type=hidden]), textarea, select",
        )
        ?.focus();
    }
  }, [resetToken, formId]);

  const [pressed, setPressed] = useState<"primary" | "another">("primary");
  // Enter in a field submits without touching Save, so the form holds the
  // same latch the button does.
  const singlePress = useSinglePress(pending);
  const submit = singlePress((event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const saveAnother = event.currentTarget.dataset.another === "true";
    if (pending) return;
    const malformed = boxFaults(shown, answers, rows, locale, t);
    const grouped = sectionFaults(shown, answers, rows);
    const refused = refusals.size + malformed.length + grouped.length > 0;
    if (requiredMissing || refused) {
      setTouched(new Set([...touched, ...missing.map((field) => field.key)]));
      showFaults(
        new Map([
          ...missing.map(
            (field) =>
              [
                field.key,
                fieldCheckSentence("required", locale, fieldLabel(field, t)),
              ] as const,
          ),
          ...malformed,
          ...grouped,
          ...refusals,
        ]),
      );
      return;
    }
    if (!refuseUnreadableField(event.currentTarget)) {
      setPressed(saveAnother ? "another" : "primary");
      onSubmit(submittedValues(fields, answers), rows, {
        another: saveAnother,
      });
    }
  });
  // A dialog titled with its one field's name says that name once.
  const [only, ...others] = shown.filter((field) => !field.divider);
  const titledByDialog =
    dialog !== undefined &&
    only !== undefined &&
    others.length === 0 &&
    dialog.title === fieldLabel(only, t);
  const linked = shown.some((field) => field.key === existingAt);
  const fieldRow = (field: CreateField, refusalId?: string) => (
    <FieldRow
      key={field.key}
      field={field}
      formId={formId}
      values={values}
      answers={answers}
      prefilled={prefilled}
      rows={rows}
      setRows={(key, next) => {
        setEdited(true);
        editedField(key);
        setRows({ ...rows, [key]: next });
      }}
      setValues={setVisibleValues}
      error={said(field.key)}
      refusedRow={refusedRow(field.key)}
      labelHidden={titledByDialog}
      answerlessRow={answerlessRow}
      refusalId={refusalId}
      below={
        existing && field.key === existingAt
          ? existingLink?.(existing)
          : undefined
      }
    />
  );
  const stack = (
    <>
      {header?.(answers, rows)}
      <SectionRuns
        fields={shown}
        formId={formId}
        values={answers}
        rows={rows}
        refusalOf={faults.of}
        isOpen={(key) => openFolds.has(key)}
        setOpen={(key, open) => setOpenFolds(withFold(openFolds, key, open))}
        renderField={fieldRow}
      />
      {/* Announced: nothing moves when a submit is refused, and the server's
          reason is the only thing saying why the form is still open. */}
      {notice}
      {!notice && (
        <WriteRefused
          {...refusalTitle(intent === "create" ? recordNoun : undefined, t)}
          message={error}
        />
      )}
      {!notice && existing && resolveExisting && !linked && (
        <Button
          type="button"
          className="create-view-existing"
          onClick={() => navigate(resolveExisting(existing.code, existing.id))}
        >
          {t("dedupe.viewExisting")}
        </Button>
      )}
    </>
  );
  const busy = (verb: "primary" | "another") => pending && pressed === verb;
  const actions = (
    <>
      <Button type="button" onClick={onClose} disabled={pending}>
        {t("create.cancel")}
      </Button>
      {another && (
        <Button
          type="button"
          pending={busy("another")}
          waiting={busy("primary")}
          busyLabel={t(SUBMIT_COPY[intent].busy)}
          onClick={() => {
            const form = document.getElementById(formId);
            if (!(form instanceof HTMLFormElement)) return;
            // Marked only for the length of this submit; Enter stays the primary's.
            form.dataset.another = "true";
            form.requestSubmit();
            delete form.dataset.another;
          }}
        >
          {t(another.label)}
        </Button>
      )}
      <Button
        variant="primary"
        type="submit"
        form={formId}
        pending={busy("primary")}
        waiting={busy("another")}
        busyLabel={t(SUBMIT_COPY[intent].busy)}
      >
        {t(submitLabel ?? SUBMIT_COPY[intent].label)}
      </Button>
    </>
  );
  if (!dialog) {
    return (
      <form id={formId} ref={faultsRoot} noValidate onSubmit={submit}>
        <div className="form-stack">{stack}</div>
        <div className="actions">{actions}</div>
      </form>
    );
  }
  return (
    <RecordFormDialog
      open={dialog.open}
      title={dialog.title}
      onClose={onClose}
      fieldCount={fields.filter((field) => !field.divider).length}
      unsaved={unsaved ?? edited}
      closeDisabled={pending}
      form={
        <form
          id={formId}
          ref={faultsRoot}
          className="form-stack"
          noValidate
          onSubmit={submit}
        >
          {stack}
        </form>
      }
      actions={actions}
    />
  );
}

function missingFields(
  shown: readonly CreateField[],
  values: Record<string, string>,
  rows: FormRows,
): CreateField[] {
  return shown.filter((field) => {
    if (answerless(field)) return false;
    if (field.type === "repeatable") {
      return !rowsRequirementMet(field, rows[field.key] ?? []);
    }
    return field.required && !(values[field.key] ?? "").trim();
  });
}

// What the browser checked before the forms set noValidate, by field key.
// That is a row whose required value is blank, and an email box whose text is
// no address. Said in the app's language, not the browser's.
function boxFaults(
  fields: readonly CreateField[],
  values: Record<string, string>,
  rows: FormRows,
  locale: Locale,
  t: (key: MessageKey) => string,
): (readonly [string, string])[] {
  return fields.flatMap((field) => {
    if (answerless(field)) return [];
    const label = fieldLabel(field, t);
    const fault =
      field.type === "repeatable"
        ? rowFault(field, rows[field.key] ?? [], locale, label)
        : field.type === "email"
          ? emailFault(values[field.key] ?? "", locale, label)
          : undefined;
    return fault ? [[field.key, fault] as const] : [];
  });
}

// A row is kept only with its required values: blanking an address must
// not delete it. Its value box, when an email, must hold an address.
function rowFault(
  field: CreateField,
  rows: readonly FormRow[],
  locale: Locale,
  label: string,
): string | undefined {
  const subFields = field.rowFields ?? [];
  const blank = rows.some((row) =>
    subFields.some((sub) => sub.required && !(row[sub.key] ?? "").trim()),
  );
  if (blank) return fieldCheckSentence("required", locale, label);
  const valueField = subFields[0];
  if (valueField?.type !== "email") return undefined;
  return rows
    .map((row) => emailFault(row[valueField.key] ?? "", locale, label))
    .find((sentence) => sentence !== undefined);
}

// A check the form makes before sending, beyond the field's own validate: a
// required field once emptied, and a day the server cannot store.
function ownCheck(
  field: CreateField,
  value: string,
  touched: ReadonlySet<string>,
  locale: Locale,
  t: (key: MessageKey) => string,
): string | undefined {
  const label = fieldLabel(field, t);
  const boxed = field.type !== "repeatable" && field.type !== "multiselect";
  if (boxed && field.required && touched.has(field.key) && !value.trim()) {
    return fieldCheckSentence("required", locale, label);
  }
  return field.type === "date"
    ? dayOutOfRange(value, locale, label)
    : undefined;
}
