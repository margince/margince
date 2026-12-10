// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { LocaleProvider } from "../i18n";
import {
  type CreateField,
  CreateRecordModal,
  type FormRows,
  RecordFormBody,
} from "./create";

// The shared create-record form (RecordFormBody + CreateRecordModal): both
// take their fields/values/error state as plain props, so no react-query or
// fetch mocking is needed here — the fe-uat render gate (fe-uat.mjs) drives
// these states directly.
const meta: Meta = {
  title: "Patterns/Create record/Form",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj;

const sizeBandField: CreateField = {
  key: "size_band",
  label: "create.sizeBand",
  type: "select",
  options: [
    { value: "1-10", label: "1-10" },
    { value: "11-50", label: "11-50" },
  ],
};

// A mix of text + select + a repeatable "emails" field — the contact create
// form's actual shape (contacts.tsx's contactCreateFields, trimmed to the
// fields that show every control kind in one screen). Option labels are
// display-ready strings, not MessageKeys — fieldControl (create.tsx) renders
// option.label verbatim, so a real screen resolves any translated option
// text (e.g. contacts.tsx's email/phone "Type" options) via useT() before
// building its CreateField array; this story's LocaleProvider is pinned to
// "en", so the English strings stand in for that already-resolved text.
const contactFields: CreateField[] = [
  { key: "full_name", label: "create.fullName", required: true },
  { key: "title", label: "create.contactTitle" },
  sizeBandField,
  {
    key: "emails",
    label: "create.email",
    type: "repeatable",
    addLabel: "field.addEmail",
    rowFields: [
      { key: "email", label: "create.email", type: "email", required: true },
      {
        key: "email_type",
        label: "field.emailType",
        type: "select",
        options: [
          { value: "work", label: "Work" },
          { value: "personal", label: "Personal" },
        ],
      },
    ],
    primaryKey: "is_primary",
  },
];

// Past six fields the form leaves the centred box for the drawer.
const companyFields: CreateField[] = [
  { key: "display_name", label: "create.displayName", required: true },
  { key: "legal_name", label: "create.legalName" },
  { key: "industry", label: "create.industry" },
  sizeBandField,
  { key: "city", label: "create.city" },
  { key: "region", label: "create.region" },
  { key: "postal_code", label: "create.postalCode" },
  { key: "country", label: "create.country" },
];

function OpenModal({
  error,
  existing,
  fields = contactFields,
  another = false,
}: Readonly<{
  error?: string | null;
  existing?: { id: string; code: string } | null;
  fields?: CreateField[];
  another?: boolean;
}>) {
  return (
    <CreateRecordModal
      open
      onClose={() => undefined}
      title="New contact"
      fields={fields}
      pending={false}
      error={error ?? null}
      existing={existing ?? null}
      resolveExisting={(_code, id) => ({ screen: "contacts", id })}
      onSubmit={() => undefined}
      submitLabel={another ? "create.saveContact" : undefined}
      another={another ? { label: "create.saveAnother" } : undefined}
    />
  );
}

export const Open: Story = {
  render: () => <OpenModal />,
};

// A second verb saves and empties the form for the next record; the primary
// keeps its place at the end of the row.
export const SaveAndAddAnother: Story = {
  render: () => <OpenModal another />,
};

export const ManyFields: Story = {
  render: () => <OpenModal fields={companyFields} />,
};

// A duplicate (409) dedupe error: the server's detail renders verbatim plus
// a "view existing" link to the collided record.
export const DedupeError: Story = {
  render: () => (
    <OpenModal
      error="email already in use"
      existing={{ id: "01X", code: "duplicate_email" }}
    />
  ),
};

function FilledFormBody() {
  const [values, setValues] = useState<Record<string, string>>({
    full_name: "Peter Neu",
    title: "Head of Procurement",
  });
  const [rows, setRows] = useState<FormRows>({
    emails: [
      {
        email: "peter@neu.example",
        email_type: "work",
        is_primary: "true",
      },
    ],
  });
  return (
    <RecordFormBody
      fields={contactFields}
      values={values}
      setValues={setValues}
      rows={rows}
      setRows={setRows}
      pending={false}
      error={null}
      onSubmit={() => undefined}
      onClose={() => undefined}
      intent="create"
    />
  );
}

// The bare form body (no modal chrome) with its fields already filled in,
// for a tighter render of just the field/control layer.
export const FormBodyFilled: Story = {
  render: FilledFormBody,
};

// Quick capture's company box: a text field that offers existing companies as
// the reader types. Filled with a picked company, so the hint says the save
// attaches it rather than creating another.
const offeredFields: CreateField[] = [
  { key: "full_name", label: "create.fullName", required: true },
  {
    key: "company_name",
    label: "create.companyName",
    offers: {
      search: async () => [
        { value: "co-acme", label: "Acme GmbH" },
        { value: "co-acme-labs", label: "Acme Labs" },
      ],
      pickedKey: "company_id",
      pickedHint: "create.companyPicked",
      newHint: "create.companyNew",
    },
  },
];

function PickedCompanyForm() {
  const [values, setValues] = useState<Record<string, string>>({
    full_name: "Dana Buyer",
    company_name: "Acme GmbH",
    company_id: "co-acme",
  });
  return (
    <RecordFormBody
      fields={offeredFields}
      values={values}
      setValues={setValues}
      rows={{}}
      setRows={() => undefined}
      pending={false}
      error={null}
      onSubmit={() => undefined}
      onClose={() => undefined}
      intent="create"
    />
  );
}

export const OfferedCompanyPicked: Story = {
  render: PickedCompanyForm,
};
