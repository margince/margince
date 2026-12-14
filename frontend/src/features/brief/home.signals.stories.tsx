// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import { dealRow } from "../../testing/home.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { NotRight } from "./home.notright";
import { HomeWorkNext } from "./home.worknext";
import { DealClocks } from "./homedealclocks";
import "./home.css";

// The small parts Home adds around its advice. The two clocks stand beside the
// call, "Not right" refuses the advice, and Work next shows when no deal needs
// the reader. The viewer reads Berlin time.
const meta: Meta = {
  title: "Shell/Home/Signals",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <ViewerZoneProvider zone="Europe/Berlin">
          <Story />
        </ViewerZoneProvider>
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj;

const callable = (timeZone: string | undefined) =>
  dealRow("d1", "act_now", {
    name: "Pilot rollout",
    recommendation_id: "a".repeat(64),
    due: { at: "2026-12-15T09:00:00Z", has_time: true, owner: "buyer" },
    action: { kind: "call", label: { verb: "call", object: "Mira Lang" } },
    contact: {
      id: "c1",
      name: "Mira Lang",
      time_zone: timeZone,
      has_phone: true,
      has_email: true,
      call: { permitted: true, verdict: "allowed", consent_recorded: true },
      email: { permitted: true, verdict: "allowed", consent_recorded: true },
      missing: [],
    },
  });

export const BuyerAndSellerClocks: Story = {
  render: () => <DealClocks row={callable("Asia/Bangkok")} />,
};

export const BuyerZoneUnknown: Story = {
  render: () => <DealClocks row={callable(undefined)} />,
};

export const NotRightMenu: Story = {
  render: () => <NotRight row={callable("Asia/Bangkok")} />,
};

export const WorkNext: Story = {
  render: () => (
    <HomeWorkNext
      items={[
        {
          id: "0195c3a0-0000-7000-8000-0000000000d1",
          name: "Framework agreement",
          company: "Nordlicht Energie",
          reason: "The buyer opened the proposal twice this week.",
        },
        {
          id: "0195c3a0-0000-7000-8000-0000000000d2",
          name: "Quarterly audit",
          reason: "No word from the buyer for three weeks.",
        },
      ]}
    />
  ),
};
