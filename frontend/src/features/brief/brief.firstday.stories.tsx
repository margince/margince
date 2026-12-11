// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { WRITES_RECORDS } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { FirstDayPanel } from "./brief.firstday";

// Home before the first Morning brief: what the page is for and when the brief
// comes. It lists no setup steps; those wait under Finish setup.

const declined = {
  data: ["morning_brief", "overnight_at_risk_sweep"].map((spec) => ({
    spec,
    state: "declined",
    credential_usable: false,
    credential_funds_agent: false,
  })),
};

const meta: Meta<typeof FirstDayPanel> = {
  title: "Shell/Home/First day",
  component: FirstDayPanel,
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /me": meRoute(WRITES_RECORDS),
        "GET /me/agent-grants": () => jsonResponse(declined),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof FirstDayPanel>;

export const BriefOff: Story = {};
export const BriefOffDark: Story = { ...BriefOff, globals: { theme: "dark" } };
