// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Fragment, type ReactNode, useId } from "react";
import { Field } from "../design-system/atoms";
import { Disclosure } from "../design-system/disclosure";
import { ErrorLine } from "../design-system/errorline";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import {
  fieldControl,
  MultiselectField,
  withRefusals,
} from "./create.controls";
import {
  answerless,
  type CreateField,
  type FormRow,
  type FormRows,
  type FormSection,
  fieldLabel,
} from "./create.fields";
import { FillButton } from "./create.fill";
import { OfferedNameControl, offeredHint } from "./create.offered";
import { RepeatableRowsField } from "./repeatablerowsfield";

type FieldRun = Readonly<{
  section?: FormSection;
  fields: readonly CreateField[];
}>;

/** The form's fields as runs: consecutive fields of one section, or fields of none. */
function sectionRuns(fields: readonly CreateField[]): FieldRun[] {
  const runs: { section?: FormSection; fields: CreateField[] }[] = [];
  for (const field of fields) {
    const last = runs.at(-1);
    if (last && last.section?.key === field.section?.key) {
      last.fields.push(field);
    } else {
      runs.push({ section: field.section, fields: [field] });
    }
  }
  return runs;
}

/** The folds that hold a refused key, a field's or a section's own. */
export function foldsHolding(
  keys: Iterable<string>,
  fields: readonly CreateField[],
): string[] {
  const refused = new Set(keys);
  const folds = new Set<string>();
  for (const field of fields) {
    const section = field.section;
    if (section?.fold && (refused.has(field.key) || refused.has(section.key))) {
      folds.add(section.key);
    }
  }
  return [...folds];
}

// A section's rule across its fields, said once per section.
export function sectionFaults(
  fields: readonly CreateField[],
  values: Record<string, string>,
  rows: FormRows,
): (readonly [string, string])[] {
  const sections = new Map(
    fields.flatMap((field) =>
      field.section?.validate
        ? [[field.section.key, field.section] as const]
        : [],
    ),
  );
  return [...sections.values()].flatMap((section) => {
    const refusal = section.validate?.(values, rows);
    return refusal ? [[section.key, refusal] as const] : [];
  });
}

export function withFold(
  folds: ReadonlySet<string>,
  key: string,
  open: boolean,
): ReadonlySet<string> {
  const next = new Set(folds);
  if (open) next.add(key);
  else next.delete(key);
  return next;
}

/** The line a section's refusal is said on, which its controls point at. */
function sectionRefusalId(formId: string, section: FormSection): string {
  return `${formId}-${section.key}-refusal`;
}

// A group under its legend, or a fold the reader opens. Its refusal stands
// under its fields, where each control's aria-describedby points.
function SectionRun({
  section,
  refusal,
  refusalId,
  open,
  onToggle,
  children,
}: Readonly<{
  section: FormSection;
  refusal?: string;
  refusalId: string;
  open: boolean;
  onToggle: (open: boolean) => void;
  children: ReactNode;
}>) {
  const t = useT();
  const hintId = useId();
  const said = refusal && <ErrorLine id={refusalId}>{refusal}</ErrorLine>;
  if (section.fold) {
    return (
      <Disclosure
        className="form-fold"
        summary={t(section.label)}
        caption={section.hint && t(section.hint)}
        open={open}
        onToggle={onToggle}
      >
        <div className="form-stack">
          {children}
          {said}
        </div>
      </Disclosure>
    );
  }
  return (
    <fieldset
      className="form-section form-stack"
      aria-describedby={section.hint ? hintId : undefined}
    >
      <legend className="t-name">{t(section.label)}</legend>
      {section.hint && (
        <p className="t-caption form-section-hint" id={hintId}>
          {t(section.hint)}
        </p>
      )}
      {children}
      {said}
    </fieldset>
  );
}

export function FieldRow({
  field,
  formId,
  values,
  answers,
  prefilled,
  rows,
  setRows,
  setValues,
  error,
  refusedRow,
  labelHidden,
  answerlessRow,
  refusalId,
  below,
}: Readonly<{
  field: CreateField;
  formId: string;
  values: Record<string, string>;
  // The values with a prefilled pick laid over them, as the form sends them.
  answers: Record<string, string>;
  prefilled: Record<string, string>;
  rows: FormRows;
  setRows: (key: string, next: FormRow[]) => void;
  setValues: (next: Record<string, string>) => void;
  error?: string;
  // The one row of a row list that `error` names.
  refusedRow?: number | null;
  labelHidden: boolean;
  answerlessRow?: (field: CreateField) => ReactNode;
  // The refusal of the section the field is in.
  refusalId?: string;
  // Drawn under the field: the way to a record its value collided with.
  below?: ReactNode;
}>) {
  const t = useT();
  if (field.divider) {
    return <p className="form-divider t-label">{fieldLabel(field, t)}</p>;
  }
  if (answerless(field)) {
    return <>{answerlessRow?.(field)}</>;
  }
  if (field.type === "repeatable") {
    return (
      <RepeatableRowsField
        field={field}
        formId={formId}
        labelHidden={labelHidden}
        error={error}
        refusedRow={refusedRow}
        refusalId={refusalId}
        rows={rows[field.key] ?? []}
        setRows={(next) => setRows(field.key, next)}
        below={below}
      />
    );
  }
  if (field.type === "multiselect") {
    return (
      <>
        <MultiselectField
          field={field}
          labelHidden={labelHidden}
          error={error}
          refusalId={refusalId}
          value={values[field.key] ?? ""}
          setValue={(next) => setValues({ ...values, [field.key]: next })}
        />
        {below}
      </>
    );
  }
  const Icon = field.icon;
  return (
    <>
      <Field
        label={fieldLabel(field, t)}
        labelHidden={labelHidden}
        required={field.required}
        icon={Icon && <Icon />}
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
                setValues({ ...latest, [field.key]: next }),
              )
        }
        error={error}
      >
        {(given) => {
          const control = withRefusals(given, [refusalId]);
          return field.offers ? (
            <OfferedNameControl
              fieldKey={field.key}
              type={field.type === "email" ? "email" : undefined}
              offers={field.offers}
              control={control}
              values={answers}
              setValues={setValues}
            />
          ) : (
            fieldControl(
              field,
              control,
              values[field.key] ?? "",
              (next) => setValues({ ...values, [field.key]: next }),
              t,
              values,
            )
          );
        }}
      </Field>
      {below}
    </>
  );
}

// A field's hint with its fill button below it, when it has one.
function withFill(
  field: CreateField,
  values: Record<string, string>,
  setValue: (next: string, latest: Record<string, string>) => void,
) {
  const hint = field.hintFor?.(values) ?? field.hint;
  if (!field.fill) return hint;
  return (
    <>
      {hint}
      <FillButton fill={field.fill} values={values} setValue={setValue} />
    </>
  );
}

export function SectionRuns({
  fields,
  formId,
  values,
  rows,
  refusalOf,
  isOpen,
  setOpen,
  renderField,
}: Readonly<{
  fields: readonly CreateField[];
  formId: string;
  // What a section's rule reads, so a refusal ends once its rule holds.
  values: Record<string, string>;
  rows: FormRows;
  refusalOf: (sectionKey: string) => string | undefined;
  isOpen: (sectionKey: string) => boolean;
  setOpen: (sectionKey: string, open: boolean) => void;
  renderField: (field: CreateField, refusalId?: string) => ReactNode;
}>) {
  return sectionRuns(fields).map((run) => {
    const { section } = run;
    if (!section) {
      return (
        <Fragment key={run.fields[0]?.key}>
          {run.fields.map((field) => renderField(field))}
        </Fragment>
      );
    }
    const holds = section.validate && !section.validate(values, rows);
    const refusal = holds ? undefined : refusalOf(section.key);
    const refusalId = sectionRefusalId(formId, section);
    return (
      <SectionRun
        key={section.key}
        section={section}
        refusal={refusal}
        refusalId={refusalId}
        open={isOpen(section.key)}
        onToggle={(open) => setOpen(section.key, open)}
      >
        {run.fields.map((field) =>
          renderField(field, refusal ? refusalId : undefined),
        )}
      </SectionRun>
    );
  });
}

// A refused create names the record it was making; an edit, and a create whose
// record has no singular name, say "Record" instead.
export function refusalTitle(
  noun: MessageKey | undefined,
  t: (key: MessageKey) => string,
) {
  return noun === undefined
    ? { titleKey: "create.notSaved" as const }
    : {
        titleKey: "create.notSavedNamed" as const,
        titleValues: { record: t(noun) },
      };
}
