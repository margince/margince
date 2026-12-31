// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import { StoryProviders, stubWithSession } from "../../testing/story-utils";
import { AddFactDialog } from "./companyfactadd";

const meta: Meta<typeof AddFactDialog> = {
  title: "Records/Company 360/Add fact",
  component: AddFactDialog,
  args: {
    open: true,
    company: { id: "o-1", is_anchor: false },
    onClose: () => {},
    onAdded: () => {},
    returnFocusTo: () => null,
  },
  render: (args) => {
    stubWithSession({}, {});
    return (
      <StoryProviders>
        <AddFactDialog {...args} />
      </StoryProviders>
    );
  },
};
export default meta;
type Story = StoryObj<typeof AddFactDialog>;

export const Default: Story = {};
export const NothingFilledIn: Story = {
  play: async () => {
    // state: the faults come from a press on Save, and no prop sets them.
    await userEvent.click(
      await within(document.body).findByRole("button", {
        name: en["co.facts.addSave"],
      }),
    );
  },
};
