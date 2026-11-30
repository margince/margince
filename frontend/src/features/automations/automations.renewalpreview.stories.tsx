// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";

import { StoryProviders } from "../../testing/story-utils";
import { RenewalPreviewDetails } from "./automations.renewalpreview";

const meta: Meta<typeof RenewalPreviewDetails> = {
  title: "Settings/Data/Automations/Renewal preview",
  component: RenewalPreviewDetails,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof RenewalPreviewDetails>;
const renewalDates = {
  missing_dates: 2,
  recurs_yearly: false,
  samples: [
    {
      entity_id: "customer-1",
      occurrence_date: "2027-01-05",
      reminder_date: "2026-12-06",
    },
  ],
};

export const OneDate: Story = {
  args: { renewal: renewalDates },
};
export const OneDateDark: Story = { ...OneDate, globals: { theme: "dark" } };
export const Annual: Story = {
  ...OneDate,
  args: { renewal: { ...renewalDates, recurs_yearly: true } },
};
export const AnnualDark: Story = { ...Annual, globals: { theme: "dark" } };
export const NoDates: Story = {
  args: { renewal: { missing_dates: 4, recurs_yearly: false, samples: [] } },
};
export const NoDatesDark: Story = { ...NoDates, globals: { theme: "dark" } };
