// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect } from "storybook/test";
import { StoryProviders } from "../testing/story-utils";
import { LeadArrival } from "./leadinquiry";

const meta = {
  title: "Components/Text and data display/Lead arrival",
  component: LeadArrival,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
} satisfies Meta<typeof LeadArrival>;
export default meta;

export const MixedArrivalDates: StoryObj<typeof LeadArrival> = {
  args: { lead: { arrived_at: "2026-08-24T08:00:00Z" } },
  render: (args) => (
    <>
      <LeadArrival lead={{ arrived_at: "unknown" }} />
      <LeadArrival {...args} />
    </>
  ),
  play: async ({ canvasElement }) => {
    await expect(canvasElement.querySelectorAll("time")).toHaveLength(1);
  },
};
