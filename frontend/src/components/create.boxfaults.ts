// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Locale } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { emailFault } from "../lib/emailshape";
import { fieldCheckSentence } from "../lib/problem";
import {
  answerless,
  type CreateField,
  type FormRow,
  type FormRows,
  fieldLabel,
} from "./create.fields";

// What the browser checked before the forms set noValidate, by field key.
// That is a row whose required value is blank, and an email box whose text is
// no address. Said in the app's language, not the browser's.
export function boxFaults(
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
