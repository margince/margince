// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type LucideProps, Mail, Phone } from "lucide-react";
import { createElement, forwardRef } from "react";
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

// A field's glyph is typed as a lucide icon. LinkedIn's is the app's own mark,
// drawn in the ink of the Email and Phone glyphs beside it.
const LinkedInGlyph = forwardRef<SVGSVGElement, LucideProps>(
  function LinkedInGlyph() {
    return createElement(
      "span",
      { className: "newcontact-ink-mark" },
      createElement(ProviderMark, { providerKey: "linkedin" }),
    );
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
      return stated(values.full_name) && !reachable
        ? t("create.contactChannelRequired")
        : undefined;
    },
  };
}

// The rows under a box add to it, so none of them claims the primary.
function moreRows(field: CreateField, label: MessageKey): CreateField {
  return { ...field, label, primaryKey: undefined, section: MORE_DETAILS };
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
    moreRows(contactEmailRows(t), "create.moreEmails"),
    moreRows(contactPhoneRows(t), "create.morePhones"),
    ...contactSourceFields(t).map(more),
    ...customFields.map(more),
  ];
}

/** Whether anything folded under More details holds a value. */
export function holdsMoreDetails(
  fields: readonly CreateField[],
  values: Readonly<Record<string, string>>,
  rows: FormRows,
): boolean {
  return fields.some(
    (field) =>
      field.section?.key === MORE_DETAILS.key &&
      (stated(values[field.key]) ||
        (rows[field.key] ?? []).some((row) => Object.values(row).some(stated))),
  );
}

// The box a refused wire field stands beside. An address or number may be named
// by its place in the list, where the Email and Phone boxes come first.
function boxOf(
  field: string,
  code: string,
  sent: Readonly<Record<string, string>>,
): string {
  if (code === CHANNEL_REQUIRED) return "email";
  if (field === "profile_url") return CONTACT_FIELDS.linkedin.wireField;
  const channel = /^(email|phone)s?(?:\[(\d+)\])?(?:\.\w+)?$/.exec(field);
  if (!channel) return field;
  const [, box = "", index] = channel;
  const first = index === undefined || index === "0";
  return first && stated(sent[box]) ? box : `${box}s`;
}

/** A 422 with each refused field named as the form names it. */
export function refusedOnForm(
  error: unknown,
  sent: Readonly<Record<string, string>>,
  t: (key: MessageKey) => string,
): unknown {
  if (!(error instanceof ProblemError)) return error;
  const { problem } = error;
  const details = problemDetails(problem);
  if (
    !isRecord(problem) ||
    !Array.isArray(details?.errors) ||
    problemFieldErrors(problem).length === 0
  ) {
    return error;
  }
  const errors = details.errors.map((entry: unknown) =>
    isRecord(entry) &&
    typeof entry.field === "string" &&
    typeof entry.code === "string"
      ? { ...entry, field: boxOf(entry.field, entry.code, sent) }
      : entry,
  );
  return new ProblemError({ ...problem, details: { ...details, errors } }, t);
}
