// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { LeftBehindNotice } from "./historyleftbehind";

const meta: Meta<typeof LeftBehindNotice> = {
  title: "Records/Record 360/Record history/Restore notice",
  component: LeftBehindNotice,
  parameters: { layout: "padded" },
  render: (args) => (
    <StoryProviders>
      <LeftBehindNotice {...args} />
    </StoryProviders>
  ),
};
export default meta;

type Story = StoryObj<typeof LeftBehindNotice>;

export const OneItem: Story = { args: { count: 1 } };

export const SeveralItems: Story = { args: { count: 4 } };
