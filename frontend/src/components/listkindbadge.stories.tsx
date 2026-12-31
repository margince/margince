// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { ListKindBadge } from "./listkindbadge";

// The badge that tells a Live List from a Shortlist. `quiet` is the form a
// table row draws, without the breathing dot.
const meta: Meta<typeof ListKindBadge> = {
  title: "Records/List kind badge",
  component: ListKindBadge,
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

type Story = StoryObj<typeof ListKindBadge>;

export const LiveList: Story = { args: { list: { list_type: "dynamic" } } };

export const Shortlist: Story = { args: { list: { list_type: "static" } } };

export const LiveListInARow: Story = {
  args: { list: { list_type: "dynamic" }, quiet: true },
};

export const ShortlistInARow: Story = {
  args: { list: { list_type: "static" }, quiet: true },
};
