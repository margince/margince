// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { grantsResponse } from "../testing/agent-grants.fixtures";
import { installFetchStub, StoryProviders } from "../testing/story-utils";
import { OvernightStoppedBanner } from "./overnightstoppedbanner";

const meta = {
  title: "Shell/Overnight preparation stopped",
  component: OvernightStoppedBanner,
  args: { stopped: ["morning_brief", "overnight_at_risk_sweep"] },
  render: ({ stopped }) => {
    installFetchStub({
      "GET /me/agent-grants": () =>
        grantsResponse("granted", (spec) => !stopped.includes(spec)),
    });
    return (
      <StoryProviders>
        <OvernightStoppedBanner />
      </StoryProviders>
    );
  },
} satisfies Meta<{ stopped: readonly string[] }>;
export default meta;
type Story = StoryObj<typeof meta>;

export const MorningBrief: Story = {};

export const MorningBriefDark: Story = { globals: { theme: "dark" } };

export const MorningBriefPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const Home: Story = { args: { stopped: ["home_review"] } };

export const Both: Story = {
  args: {
    stopped: ["morning_brief", "overnight_at_risk_sweep", "home_review"],
  },
};
