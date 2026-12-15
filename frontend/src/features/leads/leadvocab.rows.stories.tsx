// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { StoryProviders } from "../../testing/story-utils";
import { VocabRowMenu } from "./leadvocab.rows";

// One vocabulary row's menu: Rename, and Remove, which stays offered with its
// reason when the server would refuse it.
const meta: Meta = {
  title: "Settings/Sales/Leads/Vocabulary row menu",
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

const noop = () => undefined;

const openMenu: Story["play"] = async ({ canvasElement }) => {
  // state: the menu opens on a press
  await userEvent.click(
    await within(canvasElement).findByRole("button", {
      name: "Actions for Referral",
    }),
  );
  await within(canvasElement.ownerDocument.body).findByRole("button", {
    name: "Rename",
  });
};

export const BothVerbs: Story = {
  render: () => (
    <VocabRowMenu
      label="Referral"
      verbs={{ canEdit: true, canRemove: true }}
      onRename={noop}
      onRemove={noop}
    />
  ),
  play: openMenu,
};

export const RemoveRefused: Story = {
  render: () => (
    <VocabRowMenu
      label="Referral"
      verbs={{ canEdit: true, canRemove: true }}
      refusal="Leads still name this source."
      onRename={noop}
      onRemove={noop}
    />
  ),
  play: openMenu,
};
