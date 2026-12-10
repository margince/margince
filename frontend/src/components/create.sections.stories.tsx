// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, fn, userEvent, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import type { CreateField, FormRows, FormSection } from "./create.fields";
import { RecordFormBody } from "./create.form";

type Args = Readonly<{ onSubmit: (values: Record<string, string>) => void }>;

// A record form's fields drawn in sections. A group stands under its legend
// with its rule said once under it; a fold opens when the reader asks.
const meta = {
  title: "Patterns/Create record/Form sections",
  args: { onSubmit: fn() },
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
} satisfies Meta<Args>;
export default meta;

type Story = StoryObj<Args>;

const reach: FormSection = {
  key: "reach",
  label: "create.reachBy",
  hint: "create.reachByHint",
  validate: (values) =>
    values.email?.trim() || values.phone?.trim()
      ? undefined
      : "Give an email or a phone.",
};
const more: FormSection = {
  key: "more",
  label: "create.moreDetails",
  hint: "create.moreDetailsHint",
  fold: true,
};

const fields: CreateField[] = [
  { key: "full_name", label: "create.fullName" },
  { key: "email", label: "create.email", type: "email", section: reach },
  { key: "phone", label: "create.phone", section: reach },
  { key: "title", label: "create.contactTitle", section: more },
  { key: "notes", labelText: "Notes", type: "textarea", section: more },
];

function SectionedForm({
  onSubmit,
  refusedTitle,
}: Args & Readonly<{ refusedTitle?: string }>) {
  const [values, setValues] = useState<Record<string, string>>({
    full_name: "Dana Quick",
  });
  const [rows, setRows] = useState<FormRows>({});
  return (
    <RecordFormBody
      fields={fields}
      values={values}
      setValues={setValues}
      rows={rows}
      setRows={setRows}
      pending={false}
      error={null}
      fieldRefusals={
        refusedTitle ? new Map([["title", refusedTitle]]) : undefined
      }
      refusedAt={refusedTitle ? 1 : undefined}
      onSubmit={onSubmit}
      onClose={() => {}}
      intent="create"
    />
  );
}

export const FoldClosed: Story = {
  render: (args) => <SectionedForm onSubmit={args.onSubmit} />,
};

export const GroupRefused: Story = {
  render: (args) => <SectionedForm onSubmit={args.onSubmit} />,
  play: async ({ canvasElement, args }) => {
    // state: a group's rule is said only once the form is sent
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("button", { name: "Create" }));
    await canvas.findByText("Give an email or a phone.");
    await expect(args.onSubmit).not.toHaveBeenCalled();
  },
};

export const FoldOpenedByARefusal: Story = {
  render: (args) => (
    <SectionedForm
      onSubmit={args.onSubmit}
      refusedTitle="Job title must be at most 120 characters."
    />
  ),
};

export const FoldOpenedByARefusalPhone: Story = {
  ...FoldOpenedByARefusal,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
