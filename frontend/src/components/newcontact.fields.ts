// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createElement, forwardRef } from "react";
import { type LineIconProps, Mail, Phone } from "../design-system/icons";
import { ProviderMark } from "../design-system/provider-mark";
import type { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { salutationField } from "../lib/contactsalutation";
import { ProblemError } from "../lib/problem";
import {
  isRecord,
  problemDetails,
  problemFieldErrors,
} from "../lib/problembody";
import {
  CONTACT_FIELDS,
  contactCompanyField,
  contactEmailRows,
  contactPhoneRows,
  contactSourceFields,
} from "./contactformfields";
import type { CreateField, FormRows, FormSection } from "./create";
import { repeatedRowValue } from "./createrows";

// A field's glyph is typed as a line icon, so LinkedIn's own mark takes that shape.
const LinkedInGlyph = forwardRef<SVGSVGElement, LineIconProps>(
  function LinkedInGlyph() {
    return createElement(ProviderMark, { providerKey: "linkedin", ink: true });
  },
);

const MORE_DETAILS: FormSection = {
  key: "more",
  label: "create.moreDetails",
  hint: "create.moreDetailsHint",
  fold: true,
};

const CHANNEL_REQUIRED = "contact_channel_required";

function stated(value: string | undefined): boolean {
  return (value ?? "").trim() !== "";
}

function rowsHold(rows: FormRows, key: string, valueKey: string): boolean {
  return (rows[key] ?? []).some((row) => stated(row[valueKey]));
}

// A contact is created only with a way to reach them, as the server requires.
function reachSection(t: ReturnType<typeof useT>): FormSection {
  return {
    key: "reach",
    label: "create.reachBy",
    hint: "create.reachByHint",
    validate: (values, rows) => {
      const reachable =
        stated(values.email) ||
        stated(values.phone) ||
        stated(values[CONTACT_FIELDS.linkedin.key]) ||
        rowsHold(rows, "emails", "email") ||
        rowsHold(rows, "phones", "phone");
      return reachable ? undefined : t("create.contactChannelRequired");
    },
  };
}

// The rows under a box add to it, so none of them claims the primary.
function moreRows(field: CreateField, label: MessageKey): CreateField {
  return { ...field, label, primaryKey: undefined, section: MORE_DETAILS };
}

// The Email box is sent as the first address, so a row may not repeat it.
function emailRowsBesideBox(t: ReturnType<typeof useT>): CreateField {
  return {
    ...moreRows(contactEmailRows(t), "create.moreEmails"),
    validate: (_value, values = {}, rows = {}) => {
      const box = values.email?.trim();
      const repeated =
        box &&
        repeatedRowValue([{ email: box }, ...(rows.emails ?? [])], "email");
      return repeated ? t("create.emailInBox", { value: repeated }) : undefined;
    },
  };
}

/**
 * New contact's fields: who they are, how to reach them, and the rest folded.
 * A company page leaves the Company box out, since its company is chosen.
 */
export function newContactFields(
  t: ReturnType<typeof useT>,
  askCompany: boolean,
  customFields: readonly CreateField[],
): CreateField[] {
  const reach = reachSection(t);
  const more = (field: CreateField): CreateField => ({
    ...field,
    section: MORE_DETAILS,
  });
  return [
    { ...CONTACT_FIELDS.fullName, autoComplete: "name" },
    { ...CONTACT_FIELDS.title, autoComplete: "organization-title" },
    ...(askCompany ? [contactCompanyField] : []),
    {
      key: "email",
      label: "create.email",
      type: "email",
      autoComplete: "email",
      icon: Mail,
      section: reach,
    },
    {
      key: "phone",
      label: "create.phone",
      inputMode: "tel",
      autoComplete: "tel",
      icon: Phone,
      section: reach,
    },
    {
      ...CONTACT_FIELDS.linkedin,
      inputMode: "url",
      icon: LinkedInGlyph,
      section: reach,
    },
    more(salutationField(t)),
    more(CONTACT_FIELDS.firstName),
    more(CONTACT_FIELDS.lastName),
    emailRowsBesideBox(t),
    moreRows(contactPhoneRows(t), "create.morePhones"),
    ...contactSourceFields(t).map(more),
    ...customFields.map(more),
  ];
}

const COMPANY_PICK = contactCompanyField.offers?.pickedKey ?? "company_id";

// The answers a quick capture carries. The Company box keeps a memo of its pick
// beside the pick, which is the box's own state and not an answer.
const QUICK_KEYS: ReadonlySet<string> = new Set([
  CONTACT_FIELDS.fullName.key,
  CONTACT_FIELDS.title.key,
  contactCompanyField.key,
  COMPANY_PICK,
  `${COMPANY_PICK}:filled`,
  "email",
  "phone",
  CONTACT_FIELDS.linkedin.key,
]);

/**
 * Whether a submit holds an answer quick capture cannot carry. It reads only
 * what was submitted, so a resend of the same submit takes the same path.
 */
export function needsFullCreate(
  values: Readonly<Record<string, string>>,
  rows: FormRows,
): boolean {
  return (
    Object.entries(values).some(
      ([key, value]) => !QUICK_KEYS.has(key) && stated(value),
    ) ||
    Object.values(rows).some((list) =>
      list.some((row) => Object.values(row).some(stated)),
    )
  );
}

// The wire name a refusal takes when it stands at the foot: no form field
// declares it, so fieldRefusals leaves it unplaced.
export function footFieldOf(box: string): string {
  return `${box}s[]`;
}

// The box a refused wire field stands beside. An address or number may be named
// by its place in the list, where the Email and Phone boxes come first. A row
// under More keeps that place, counted from its own first row.
function boxOf(
  field: string,
  code: string,
  sent: Readonly<Record<string, string>>,
  rows: FormRows,
): string {
  if (code === CHANNEL_REQUIRED) return "email";
  if (field === "profile_url") return CONTACT_FIELDS.linkedin.wireField;
  const channel = /^(email|phone)s?(?:\[(\d+)\])?(?:\.\w+)?$/.exec(field);
  if (!channel) return field;
  const [, box = "", index] = channel;
  const inBox = stated(sent[box]);
  if (index !== undefined) {
    const row = Number(index) - (inBox ? 1 : 0);
    return row < 0 ? box : `${box}s[${row}].${box}`;
  }
  if (!rowsHold(rows, `${box}s`, box)) return inBox ? box : `${box}s`;
  // An erased address or a list past its cap is refused for the whole list.
  // Neither the box nor a row can claim it, so it stands at the foot.
  return inBox ? footFieldOf(box) : `${box}s`;
}

// The server names a refused field as the wire does; the reader looks for it
// beside the box they typed it in.
export function refusedOnForm(
  error: unknown,
  sent: Readonly<Record<string, string>>,
  rows: FormRows,
  t: (key: MessageKey) => string,
): unknown {
  if (!(error instanceof ProblemError)) return error;
  const { problem } = error;
  if (problemFieldErrors(problem).length === 0) return error;
  // A copy, so the error the caller caught keeps the server's own field names.
  const placed = structuredClone(problem);
  const errors = problemDetails(placed)?.errors;
  for (const entry of Array.isArray(errors) ? errors : []) {
    if (
      isRecord(entry) &&
      typeof entry.field === "string" &&
      typeof entry.code === "string"
    ) {
      entry.field = boxOf(entry.field, entry.code, sent, rows);
    }
  }
  return new ProblemError(placed, t);
}
