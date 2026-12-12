// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import type { FormRows } from "../../components/create.fields";
import { RecordFormBody } from "../../components/create.form";
import { useLocale, useT } from "../../i18n";
import { StoryProviders } from "../../testing/story-utils";
import { billingEditFields } from "./dealbilling.edit";

const meta = {
  title: "Records/Deal 360/Billing on edit",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;
type Story = StoryObj;
function BillingForm({ rounded = false }: Readonly<{ rounded?: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const [values, setValues] = useState<Record<string, string>>({
    billing_months: "3",
    billing_model: "recurring",
  });
  const [rows, setRows] = useState<FormRows>({});
  const preview = {
    currency: "EUR",
    unit_price_minor: 33333,
    contract_total_minor: 99999,
    difference_minor: rounded ? -1 : 0,
  };
  return (
    <RecordFormBody
      fields={billingEditFields(
        t,
        {
          enabled: true,
          canPrice: true,
          preview,
          failed: false,
          loading: false,
        },
        locale,
      )}
      values={values}
      setValues={setValues}
      rows={rows}
      setRows={setRows}
      pending={false}
      error={null}
      onSubmit={() => {}}
      onClose={() => {}}
      intent="save"
    />
  );
}
export const Monthly: Story = {
  render: () => (
    <StoryProviders>
      <BillingForm />
    </StoryProviders>
  ),
};
export const Rounding: Story = {
  render: () => (
    <StoryProviders>
      <BillingForm rounded />
    </StoryProviders>
  ),
};
