// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { OverflowMenu } from "../../design-system/overflowmenu";
import { en } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import { CustomFieldChoices } from "./customfields.choices";
import { OptionRows } from "./customfields.optionrows";
import "./customfields.css";

// The row that edits a choice field's options, drawn as the field table's menu
// draws it.
const meta: Meta = {
  title: "Settings/Sales/Records and fields/Field choices",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj;

type CustomField = components["schemas"]["CustomField"];

const field = (over: Partial<CustomField> = {}): CustomField => ({
  id: "01J2Z3K4M5N6P7Q8R9S0T1U2V5",
  object: "deal",
  label: "Procurement route",
  slug: "procurement_route",
  type: "picklist",
  status: "active",
  column_name: "cf_procurement_route",
  options: ["Direct", "Reseller"],
  show_in_create: true,
  reportable: false,
  created_by: "u1",
  created_at: "2026-06-22T14:09:00Z",
  updated_at: "2026-06-22T14:09:00Z",
  version: 1,
  ...over,
});

export const InTheFieldMenu: Story = {
  render: () => (
    <OverflowMenu label="Actions for Procurement route" glyphs="action">
      <CustomFieldChoices field={field()} />
    </OverflowMenu>
  ),
  play: async ({ canvasElement }) => {
    // state: the menu opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: "Actions for Procurement route",
      }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("button", {
      name: en["cf.choices.edit"],
    });
  },
};

/** Two rows with the same choice: every row is marked, and the reason shows once. */
export const RepeatedChoice: Story = {
  render: () => (
    <OptionRows
      options={["Direct", "Reseller", "Direct"]}
      onChange={() => {}}
      aside={(option) => (
        <span className="t-caption">
          {option === "Reseller" ? "4 deals" : "11 deals"}
        </span>
      )}
      error="Each choice must be different."
    />
  ),
};
