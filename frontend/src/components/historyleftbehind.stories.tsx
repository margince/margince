// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { EntryLeftBehind } from "./historyleftbehind";

const left = (count: number) => ({
  left_behind: Array.from({ length: count }, () => ({ kind: "tag" as const })),
});

const meta: Meta<typeof EntryLeftBehind> = {
  title: "Records/Record 360/Record history/Restore notice",
  component: EntryLeftBehind,
  parameters: { layout: "padded" },
  render: (args) => (
    <StoryProviders>
      <EntryLeftBehind {...args} />
    </StoryProviders>
  ),
};
export default meta;

type Story = StoryObj<typeof EntryLeftBehind>;

export const OneItem: Story = { args: { entry: left(1) } };

export const SeveralItems: Story = { args: { entry: left(4) } };
