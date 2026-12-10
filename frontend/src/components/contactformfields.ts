// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryClient } from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { EMAIL_TYPE_LABEL, PHONE_TYPE_LABEL } from "../format/contactchannels";
import { GREETING_REGISTER_LABEL } from "../format/greetingregister";
import type { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { salutationChoice, salutationField } from "../lib/contactsalutation";
import { unwrap } from "../lib/problem";
import { listedSocial } from "../lib/socialplatforms";
import { TEXT_LIMITS } from "../lib/textlimits_gen";
import { addressPatch } from "./companyform";
import type { CreateField, FormRow, FormRows } from "./create";
import type { NameOffer } from "./create.offered";
import { withPrimaryDefault } from "./createrows";
import { searchCompanies } from "./filterreference";
import { normalizeProfileUrl } from "./profileurl";

// Creation and Details share the field definitions and collection mappers.
// The update mapper sends only fields submitted by the active editor.

type CreateContactRequest = components["schemas"]["CreateContactRequest"];
type UpdateContactRequest = components["schemas"]["UpdateContactRequest"];

function asEmailType(value: string | undefined): "work" | "personal" | "other" {
  return value === "personal" || value === "other" ? value : "work";
}

function asPhoneType(
  value: string | undefined,
): "work" | "mobile" | "home" | "other" {
  return value === "mobile" || value === "home" || value === "other"
    ? value
    : "work";
}

// The email rows a writer supplied, blank ones dropped and position taken from
// where each one sits in the list.
//
// ONE MAPPER FOR BOTH REQUESTS, because `ContactEmailInput` is one schema for
// both: create and update describing an address differently is exactly what
// that shared schema exists to prevent.
function contactEmailInputs(rows: FormRows) {
  return withPrimaryDefault(
    (rows.emails ?? [])
      .filter((row) => (row.email ?? "").trim().length > 0)
      .map((row, index) => ({
        email: (row.email ?? "").trim(),
        email_type: asEmailType(row.email_type),
        is_primary: row.is_primary === "true",
        position: index,
      })),
  );
}

// The phone rows, the same way and for the same reason.
function contactPhoneInputs(rows: FormRows) {
  return withPrimaryDefault(
    (rows.phones ?? [])
      .filter((row) => (row.phone ?? "").trim().length > 0)
      .map((row, index) => ({
        phone: (row.phone ?? "").trim(),
        phone_type: asPhoneType(row.phone_type),
        is_primary: row.is_primary === "true",
        position: index,
      })),
  );
}

// The first work address typed, the Email box or a primary row first, once it
// reads as a whole address.
export function workEmailAddress(
  rows: FormRows,
  values: Readonly<Record<string, string>> = {},
): string | undefined {
  const work = withEmailBox(values, rows).filter(
    (row) => asEmailType(row.email_type) === "work",
  );
  const [first] = [...work].sort(
    (a, b) => Number(b.is_primary === "true") - Number(a.is_primary === "true"),
  );
  const address = (first?.email ?? "").trim();
  const parts = address.split("@");
  const domain = parts[1] ?? "";
  const dot = domain.indexOf(".", 1);
  return parts.length === 2 &&
    parts[0] !== "" &&
    dot > 0 &&
    dot < domain.length - 1 &&
    !/\s/.test(address)
    ? address
    : undefined;
}

async function companyForAddress(email: string): Promise<readonly NameOffer[]> {
  const { company } = unwrap(
    await api.GET("/companies/for-address", { params: { query: { email } } }),
  );
  return company
    ? [{ value: company.company_id, label: company.company_name }]
    : [];
}

// The employer box of every contact create: a pick sends `company_id`, a typed
// name creates a company, and an untouched box takes a work email's company.
export const contactCompanyField: CreateField = {
  key: "company_name",
  label: "create.companyName",
  offers: {
    search: searchCompanies,
    pickedKey: "company_id",
    pickedHint: "create.companyPicked",
    newHint: "create.companyNew",
    prefill: {
      from: workEmailAddress,
      find: companyForAddress,
      hint: "create.companyPrefilled",
    },
  },
};

// The company whose page a create runs on, which files the contact under it.
export type HomeCompany = Readonly<{
  id: string;
  name: string;
  // The list on the company page that shows the new contact.
  listKey: string;
}>;

// A new contact changes the companies list: the contact count of the company it
// joins, or a company the create made from a typed name.
export function refreshCompaniesAfterContact(
  client: QueryClient,
): Promise<void> {
  return client.invalidateQueries({ queryKey: ["companies"] });
}

// The contract refuses both together, so the request says what the reader chose.
export function companyChoice(values: Record<string, string>) {
  const companyId = values.company_id?.trim();
  return companyId
    ? { company_id: companyId }
    : { company_name: values.company_name?.trim() || undefined };
}

// The Email box as the primary work row, ahead of the rows typed under it.
function withEmailBox(
  values: Readonly<Record<string, string>>,
  rows: FormRows,
): FormRow[] {
  const typed = values.email?.trim();
  const box = typed
    ? [{ email: typed, email_type: "work", is_primary: "true" }]
    : [];
  return [...box, ...(rows.emails ?? [])];
}

// The Phone box, the same way.
function withPhoneBox(
  values: Readonly<Record<string, string>>,
  rows: FormRows,
): FormRow[] {
  const typed = values.phone?.trim();
  const box = typed
    ? [{ phone: typed, phone_type: "work", is_primary: "true" }]
    : [];
  return [...box, ...(rows.phones ?? [])];
}

// The create-contact request body. A blank scalar is left out rather than sent
// empty, and the Email and Phone boxes lead the emails and phones rows.
export function mapContactBody(
  values: Record<string, string>,
  rows: FormRows,
): CreateContactRequest {
  const linkedin = values["social.linkedin"]?.trim();
  const emails = contactEmailInputs({ emails: withEmailBox(values, rows) });
  const phones = contactPhoneInputs({ phones: withPhoneBox(values, rows) });
  return {
    full_name: (values.full_name ?? "").trim(),
    first_name: values.first_name?.trim() || undefined,
    last_name: values.last_name?.trim() || undefined,
    title: values.title?.trim() || undefined,
    salutation: salutationChoice(values),
    social: linkedin ? { linkedin: normalizeProfileUrl(linkedin) } : undefined,
    emails: emails.length > 0 ? emails : undefined,
    phones: phones.length > 0 ? phones : undefined,
    ...companyChoice(values),
    ...statedSource(values),
    source: "manual",
  };
}

// The stated source and its note, sent only when the user gave one.
function statedSource(values: Record<string, string>) {
  const source = values.acquisition_source ?? "";
  const note = values.acquisition_note?.trim() || undefined;
  return isStatedSource(source)
    ? { acquisition_source: source, acquisition_note: note }
    : { acquisition_note: note };
}

function isStatedSource(
  value: string,
): value is keyof typeof STATED_SOURCE_LABEL {
  return Object.hasOwn(STATED_SOURCE_LABEL, value);
}

function stringField(value: unknown): string {
  return typeof value === "string" ? value : "";
}

// The register the form holds: unset and an unknown value both clear it, and a
// form that never showed the field leaves it alone.
function greetingRegisterChoice(
  values: Record<string, unknown>,
): UpdateContactRequest["greeting_register"] {
  if (!Object.hasOwn(values, "greeting_register")) {
    return undefined;
  }
  const choice = values.greeting_register;
  return choice === "formal" || choice === "familiar" ? choice : null;
}

// Builds the PATCH body.
//
// `emails` and `phones` REPLACE their sets rather than adding to them, which is
// what a correction needs: a bounced address is fixed by sending the set that
// should stand, and an append-only field could never remove the one that is
// dead. So an empty list is SENT, not omitted — a contact whose last address
// was wrong and is now gone is a real answer, and omitting it would silently
// keep the address the reader just deleted.
//
// `rows` is absent only where a caller has no repeatable fields at all; the
// contact form always has both, so the sets go out on every save.
export function mapContactUpdate(
  values: Record<string, unknown>,
  rows?: FormRows,
): UpdateContactRequest {
  const scalar = (key: string) =>
    Object.hasOwn(values, key)
      ? stringField(values[key]).trim() || null
      : undefined;
  return {
    full_name: stringField(values.full_name).trim() || undefined,
    first_name: scalar("first_name"),
    last_name: scalar("last_name"),
    title: scalar("title"),
    salutation: salutationChoice(values),
    greeting_register: greetingRegisterChoice(values),
    owner_id: scalar("owner_id"),
    visibility:
      values.visibility === "workspace" || values.visibility === "owner"
        ? values.visibility
        : undefined,
    // The server merges `social` key by key, so a cleared link goes as "",
    // which removes it.
    social: Object.hasOwn(values, "social.linkedin")
      ? {
          linkedin: scalar("social.linkedin")
            ? normalizeProfileUrl(stringField(values["social.linkedin"]))
            : "",
        }
      : undefined,
    address: addressPatch(values),
    emails:
      rows && Object.hasOwn(rows, "emails")
        ? contactEmailInputs(rows)
        : undefined,
    phones:
      rows && Object.hasOwn(rows, "phones")
        ? contactPhoneInputs(rows)
        : undefined,
  };
}

// A contact's own fields, shared by the create and the edit forms.
export const CONTACT_FIELDS = {
  fullName: {
    key: "full_name",
    label: "create.fullName",
    required: true,
    maxLength: TEXT_LIMITS.label,
  },
  firstName: {
    key: "first_name",
    label: "create.firstName",
    maxLength: TEXT_LIMITS.label,
  },
  lastName: {
    key: "last_name",
    label: "create.lastName",
    maxLength: TEXT_LIMITS.label,
  },
  title: {
    key: "title",
    label: "create.contactTitle",
    maxLength: TEXT_LIMITS.label,
  },
  linkedin: {
    key: "social.linkedin",
    label: "create.linkedin",
    wireField: "linkedin_url",
  },
} satisfies Record<string, CreateField>;

// Takes t because the Type options are display text: fieldControl
// (create.controls.tsx) renders option.label as given.
export function contactEmailRows(t: ReturnType<typeof useT>): CreateField {
  return {
    key: "emails",
    label: "create.email",
    type: "repeatable",
    addLabel: "field.addEmail",
    editLabel: "field.editEmails",
    rowFields: [
      {
        key: "email",
        label: "create.email",
        type: "email",
        required: true,
      },
      {
        key: "email_type",
        label: "field.emailType",
        type: "select",
        options: Object.entries(EMAIL_TYPE_LABEL).map(([value, label]) => ({
          value,
          label: t(label),
        })),
      },
    ],
    primaryKey: "is_primary",
    rowsUnique: true,
    typeKey: "email_type",
    typeDefault: "work",
  };
}

export function contactPhoneRows(t: ReturnType<typeof useT>): CreateField {
  return {
    key: "phones",
    label: "create.phone",
    type: "repeatable",
    addLabel: "field.addPhone",
    editLabel: "field.editPhones",
    rowFields: [
      { key: "phone", label: "create.phone", required: true },
      {
        key: "phone_type",
        label: "field.phoneType",
        type: "select",
        options: Object.entries(PHONE_TYPE_LABEL).map(([value, label]) => ({
          value,
          label: t(label),
        })),
      },
    ],
    primaryKey: "is_primary",
    typeKey: "phone_type",
    typeDefault: "work",
  };
}

// Where the contact came from, which only a create asks.
export function contactSourceFields(t: ReturnType<typeof useT>): CreateField[] {
  return [
    {
      key: "acquisition_source",
      label: "create.acquisitionSource",
      type: "select",
      options: Object.entries(STATED_SOURCE_LABEL).map(([value, label]) => ({
        value,
        label: t(label),
      })),
      hint: t("create.acquisitionSourceHint"),
    },
    {
      key: "acquisition_note",
      label: "create.acquisitionNote",
      type: "textarea",
      maxLength: 500,
      requiredWhen: (values) => values.acquisition_source === "other",
    },
  ];
}

export function contactCreateFields(t: ReturnType<typeof useT>): CreateField[] {
  return [
    salutationField(t),
    CONTACT_FIELDS.fullName,
    CONTACT_FIELDS.firstName,
    CONTACT_FIELDS.lastName,
    CONTACT_FIELDS.title,
    contactCompanyField,
    CONTACT_FIELDS.linkedin,
    contactEmailRows(t),
    contactPhoneRows(t),
    ...contactSourceFields(t),
  ];
}

// Where a contact typed in by hand came from. The contact's privacy page
// prints the answer, so "source unknown" is left for when none was given.
const STATED_SOURCE_LABEL: Readonly<
  Record<NonNullable<CreateContactRequest["acquisition_source"]>, MessageKey>
> = {
  met_in_person: "create.source.metInPerson",
  business_card: "create.source.businessCard",
  referral: "create.source.referral",
  website: "create.source.website",
  other: "create.source.other",
};

// The employer is an edge, edited on the Company card.
const CREATE_ONLY = new Set([
  contactCompanyField.key,
  "acquisition_source",
  "acquisition_note",
]);

// The register a rep sets once so every draft to the contact opens the same way.
// The empty option clears it, which hands the choice back to Margince.
function greetingRegisterField(t: ReturnType<typeof useT>): CreateField {
  return {
    key: "greeting_register",
    label: "create.greetingRegister",
    type: "select",
    options: [
      { value: "", label: t("create.greetingRegister.unset") },
      ...Object.entries(GREETING_REGISTER_LABEL).map(([value, label]) => ({
        value,
        label: t(label),
      })),
    ],
    hint: t("create.greetingRegisterHint"),
  };
}

export function contactEditFields(t: ReturnType<typeof useT>): CreateField[] {
  return contactCreateFields(t)
    .filter((field) => !CREATE_ONLY.has(field.key))
    .flatMap((field) =>
      field.key === "salutation" ? [field, greetingRegisterField(t)] : [field],
    );
}

// Compare replace-sets in their request shape; row ids and server metadata
// are not editable values. Position comes from the displayed row order.
export function contactEditComparison(
  record: components["schemas"]["Contact"],
) {
  const social = listedSocial(record.social);
  return {
    ...record,
    // The form opens a missing link as an empty field, so an untouched one is no change.
    social: { ...social, linkedin: social.linkedin ?? "" },
    emails: withPrimaryDefault(
      (record.emails ?? []).map((row, position) => ({
        email: row.email,
        email_type: row.email_type ?? "work",
        is_primary: row.is_primary,
        position,
      })),
    ),
    phones: withPrimaryDefault(
      (record.phones ?? []).map((row, position) => ({
        phone: row.phone,
        phone_type: row.phone_type ?? "work",
        is_primary: row.is_primary,
        position,
      })),
    ),
  };
}
