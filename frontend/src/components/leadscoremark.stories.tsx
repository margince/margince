// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { LocaleProvider } from "../i18n";
import { LeadScoreMark } from "./leadscoremark";

const meta: Meta<typeof LeadScoreMark> = {
  title: "Components/Text and data display/Lead score mark",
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

export const Hot: Story = { args: { lead: { score: 92 } } };
export const Warm: Story = { args: { lead: { score: 64 } } };
export const Cool: Story = { args: { lead: { score: 41 } } };
export const BelowTheBands: Story = { args: { lead: { score: 12 } } };
