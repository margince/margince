// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { companyCreateFields } from "../../components/companyform";
import { contactCreateFields } from "../../components/contactformfields";
import type { CreateField, FormRow } from "../../components/create";
import { RepeatableRowsField } from "../../components/repeatablerowsfield";
import {
  type Locale,
  LocaleProvider,
  type Translator,
  useLocale,
  useT,
} from "../../i18n";
import type { MessageKey } from "../../i18n/en";

// The repeatable-row field on its own, in the states the row list decides.
// A single row has no Primary and no move buttons, and the group's label names
// its box. From two rows the first loses only move-up, the last only move-down.
// Move and remove controls carry the row's ordinal in their accessible names
// ("Move row 3 up"). The list must be long enough for those to differ.
// The field definitions are the contact and company forms' real ones.
const meta: Meta = {
  title: "Patterns/Create record/Repeatable rows",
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

type FieldSource = (t: Translator, locale: Locale) => CreateField[];

function RowsField({
  source,
  fieldKey,
  initial,
  labelHidden,
  error,
}: Readonly<{
  source: FieldSource;
  fieldKey: string;
  initial: FormRow[];
  labelHidden?: boolean;
  error?: MessageKey;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const field = source(t, locale).find(
    (candidate) => candidate.key === fieldKey,
  );
  if (!field) {
    throw new Error(
      `the form no longer declares a '${fieldKey}' field; point this story at the repeatable field that replaced it`,
    );
  }
  const [rows, setRows] = useState(initial);
  return (
    <RepeatableRowsField
      field={field}
      formId="story-record"
      rows={rows}
      setRows={setRows}
      labelHidden={labelHidden}
      error={error && t(error)}
    />
  );
}

const fourPhones: FormRow[] = [
  { phone: "+49 30 123456", phone_type: "work", is_primary: "true" },
  { phone: "+49 171 555001", phone_type: "mobile" },
  { phone: "+49 30 987654", phone_type: "home" },
  { phone: "+49 89 224466", phone_type: "other" },
];

/** One row: nothing to order or choose between, and one label over the box. */
export const SingleRow: Story = {
  render: () => (
    <RowsField
      source={contactCreateFields}
      fieldKey="phones"
      initial={[
        { phone: "+49 30 123456", phone_type: "work", is_primary: "true" },
      ]}
    />
  ),
};

/** Two rows: Primary and the move buttons appear, and each box takes its label. */
export const TwoRows: Story = {
  render: () => (
    <RowsField
      source={contactCreateFields}
      fieldKey="phones"
      initial={fourPhones.slice(0, 2)}
    />
  ),
};

/**
 * Four rows: the first disables move-up, the last move-down, the middle two
 * keep both, and the ordinal accessible names run from row 1 to row 4.
 */
export const ReorderableList: Story = {
  render: () => (
    <RowsField
      source={contactCreateFields}
      fieldKey="phones"
      initial={fourPhones}
    />
  ),
};

/** The same list against the dark ground. */
export const ReorderableListDark: Story = {
  ...ReorderableList,
  globals: { theme: "dark" },
};

/**
 * Inside a dialog titled for the field, the group label is left out.
 * The first row's column labels stay; later rows keep theirs for screen readers.
 */
export const EmailsTitledByDialog: Story = {
  render: () => (
    <RowsField
      source={contactCreateFields}
      fieldKey="emails"
      labelHidden
      initial={[
        { email: "carol@demo.test", email_type: "work", is_primary: "true" },
        { email: "carol.home@demo.test", email_type: "personal" },
      ]}
    />
  ),
};

/** A refusal of the rows reads under them, above Add. */
export const RefusedRows: Story = {
  render: () => (
    <RowsField
      source={contactCreateFields}
      fieldKey="emails"
      error="common.fieldInvalid"
      initial={[{ email: "noreply@demo.test", email_type: "work" }]}
    />
  ),
};

/** A row with one subfield: the value, then Primary and the row verbs. */
export const DomainsOneSubfield: Story = {
  render: () => (
    <RowsField
      source={companyCreateFields}
      fieldKey="domains"
      initial={[
        { domain: "demo.test", is_primary: "true" },
        { domain: "demo-group.test" },
      ]}
    />
  ),
};

/**
 * A phone-wide column: each row folds to the value over its details. Every row
 * shows its own labels, since no first row heads a column here.
 */
export const NarrowColumn: Story = {
  decorators: [
    (Story) => (
      <div style={{ maxInlineSize: "19.125rem" }}>
        <Story />
      </div>
    ),
  ],
  render: () => (
    <RowsField
      source={contactCreateFields}
      fieldKey="phones"
      initial={fourPhones.slice(0, 2)}
    />
  ),
};
