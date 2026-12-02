import {
  type FormEvent,
  Fragment,
  type ReactNode,
  useEffect,
  useId,
  useState,
} from "react";
import { Button, Field } from "../design-system/atoms";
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
import { fieldControl, MultiselectField } from "./create.controls";
import {
  answerless,
  type CreateField,
  dayOutOfRange,
  type FormRow,
  type FormRows,
  fieldLabel,
  rowsRequirementMet,
  submittedValues,
  visibleFields,
} from "./create.fields";
import { FillButton } from "./create.fill";
import {
  OfferedNameControl,
  offeredHint,
  usePrefilledPick,
} from "./create.offered";
import { repeatedRowValue } from "./createrows";
import { RepeatableRowsField } from "./repeatablerowsfield";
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
  refusedAt,
  existing,
  resolveExisting,
  notice,
  onSubmit,
  onClose,
  intent,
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
  // When the submit the server refused was sent; each new one moves focus.
  refusedAt?: number;
  // A duplicate (409)'s collided record and the screen's route to it: both
  // present, the "view existing" link renders under the error.
  existing?: { id: string; code: string } | null;
  resolveExisting?: (code: string, id: string) => Route;
  // A refusal the screen answers with its own verbs, drawn in place of the
  // error line and the "view existing" link.
  notice?: ReactNode;
  onSubmit: (values: Record<string, string>, rows?: FormRows) => void;
  onClose: () => void;
  intent: SubmitIntent;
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
  const [refusalShown, setRefusalShown] = useState<number>();
  if (refusedAt !== refusalShown) {
    setRefusalShown(refusedAt);
    faults.show(
      refusedAt === undefined ? new Map() : (fieldRefusals ?? new Map()),
    );
  }
  // Each opening starts unchanged; a close that is not a save asks only after an edit.
  if (dialog && dialog.open !== editedOpen) {
    setEditedOpen(dialog.open);
    setEdited(false);
    setTouched(new Set());
    faults.show(new Map());
  }
  const setVisibleValues = (next: Record<string, string>) => {
    const changed = Object.keys(next).filter(
      (key) => next[key] !== values[key],
    );
    setEdited(true);
    setTouched(new Set([...touched, ...changed]));
    for (const key of changed) faults.edited(key);
    setValues(submittedValues(fields, next));
  };
  const missing = shown.filter((field) => {
    if (answerless(field)) return false;
    if (field.type === "repeatable") {
      return !rowsRequirementMet(field, rows[field.key] ?? []);
    }
    return field.required && !(values[field.key] ?? "").trim();
  });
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

  // Enter in a field submits without touching Save, so the form holds the
  // same latch the button does.
  const singlePress = useSinglePress(pending);
  const submit = singlePress((event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (pending) return;
    const malformed = boxFaults(shown, answers, rows, locale, t);
    if (requiredMissing || refusals.size > 0 || malformed.length > 0) {
      setTouched(new Set([...touched, ...missing.map((field) => field.key)]));
      faults.show(
        new Map([
          ...missing.map(
            (field) =>
              [
                field.key,
                fieldCheckSentence("required", locale, fieldLabel(field, t)),
              ] as const,
          ),
          ...malformed,
          ...refusals,
        ]),
      );
      return;
    }
    if (!refuseUnreadableField(event.currentTarget)) {
      onSubmit(submittedValues(fields, answers), rows);
    }
  });
  // A dialog titled with its one field's name says that name once.
  const [only, ...others] = shown.filter((field) => !field.divider);
  const titledByDialog =
    dialog !== undefined &&
    only !== undefined &&
    others.length === 0 &&
    dialog.title === fieldLabel(only, t);
  const stack = (
    <>
      {shown.map((field) => {
        if (field.divider) {
          return (
            <p className="form-divider t-label" key={field.key}>
              {fieldLabel(field, t)}
            </p>
          );
        }
        if (answerless(field)) {
          return <Fragment key={field.key}>{answerlessRow?.(field)}</Fragment>;
        }
        if (field.type === "repeatable") {
          return (
            <RepeatableRowsField
              key={field.key}
              field={field}
              formId={formId}
              labelHidden={titledByDialog}
              error={said(field.key)}
              rows={rows[field.key] ?? []}
              setRows={(next) => {
                setEdited(true);
                faults.edited(field.key);
                setRows({ ...rows, [field.key]: next });
              }}
            />
          );
        }
        if (field.type === "multiselect") {
          return (
            <MultiselectField
              key={field.key}
              field={field}
              labelHidden={titledByDialog}
              error={said(field.key)}
              value={values[field.key] ?? ""}
              setValue={(next) =>
                setVisibleValues({ ...values, [field.key]: next })
              }
            />
          );
        }
        return (
          <Field
            key={field.key}
            label={fieldLabel(field, t)}
            labelHidden={titledByDialog}
            required={field.required}
            hint={
              field.offers
                ? offeredHint(
                    field.offers,
                    field.key,
                    answers,
                    t,
                    Object.hasOwn(prefilled, field.key),
                  )
                : withFill(field, values, (next, latest) =>
                    setVisibleValues({ ...latest, [field.key]: next }),
                  )
            }
            error={said(field.key)}
          >
            {(control) =>
              field.offers ? (
                <OfferedNameControl
                  fieldKey={field.key}
                  type={field.type === "email" ? "email" : undefined}
                  offers={field.offers}
                  control={control}
                  values={answers}
                  setValues={setVisibleValues}
                />
              ) : (
                fieldControl(
                  field,
                  control,
                  values[field.key] ?? "",
                  (next) => setVisibleValues({ ...values, [field.key]: next }),
                  t,
                  values,
                )
              )
            }
          </Field>
        );
      })}
      {/* Announced: nothing moves when a submit is refused, and the server's
          reason is the only thing saying why the form is still open. */}
      {notice}
      {!notice && <WriteRefused titleKey="create.notSaved" message={error} />}
      {!notice && existing && resolveExisting && (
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
  const actions = (
    <>
      <Button type="button" onClick={onClose} disabled={pending}>
        {t("create.cancel")}
      </Button>
      <Button
        variant="primary"
        type="submit"
        form={formId}
        pending={pending}
        busyLabel={t(SUBMIT_COPY[intent].busy)}
      >
        {t(SUBMIT_COPY[intent].label)}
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

// A field's hint with its fill button below it, when it has one.
function withFill(
  field: CreateField,
  values: Record<string, string>,
  setValue: (next: string, latest: Record<string, string>) => void,
) {
  if (!field.fill) return field.hint;
  return (
    <>
      {field.hint}
      <FillButton fill={field.fill} values={values} setValue={setValue} />
    </>
  );
}
