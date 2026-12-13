// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { LocaleProvider } from "../../i18n";
import { LeadScoreMark } from "./leadscoremark";

// The three-bar mark for each band of the lead list: Hot, Warm, Cool, and a
// score below the lowest band, which draws nothing.
const meta: Meta<typeof LeadScoreMark> = {
  title: "Shell/Home/Lead score mark",
  component: LeadScoreMark,
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof LeadScoreMark>;

export const Hot: Story = { args: { score: 92 } };
export const Warm: Story = { args: { score: 64 } };
export const Cool: Story = { args: { score: 41 } };
export const BelowTheBands: Story = { args: { score: 12 } };
