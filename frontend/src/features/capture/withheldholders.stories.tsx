// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import type { EmailHolder } from "./mailshareapi";
import "./emailaccesseditor.css";
import { WithheldHolders } from "./withheldholders";

const ACTIVITY = "01a05500-0000-7000-8000-0000000000a1";

const holder = (over: Partial<EmailHolder>): EmailHolder => ({
  kind: "member",
  name: "Ana Fischer",
  left: false,
  ask_goes_to: "holder",
  request: "none",
  can_ask: true,
  ...over,
});

function holding(...holders: EmailHolder[]) {
  return () => {
    installFetchStub({});
    return (
      <StoryProviders>
        <div style={{ maxWidth: 620 }}>
          <WithheldHolders activityId={ACTIVITY} holders={holders} />
        </div>
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof WithheldHolders> = {
  title: "Records/Record 360/Withheld email holders",
  component: WithheldHolders,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof WithheldHolders>;

const bao = holder({ name: "Bao Nguyen" });

export const CanAsk: Story = { render: holding(holder({}), bao) };

export const CanAskDark: Story = {
  ...CanAsk,
  globals: { theme: "dark" },
};

export const Asked: Story = {
  render: holding(
    holder({
      request: "asked",
      asked_at: "2026-09-01T09:15:00Z",
      can_ask: false,
    }),
  ),
};

export const Declined: Story = {
  render: holding(holder({ request: "declined", can_ask: false })),
};

export const StandIn: Story = {
  render: holding(holder({ left: true, ask_goes_to: "stand_in" })),
};

export const NobodyTookOver: Story = {
  render: holding(
    holder({
      name: null,
      left: true,
      ask_goes_to: "nobody",
      can_ask: false,
    }),
  ),
};

export const SharedMailbox: Story = {
  render: holding(
    holder({
      kind: "shared_mailbox",
      name: "sales@example.org",
      ask_goes_to: "nobody",
      can_ask: false,
    }),
  ),
};

export const CanAskPhone: Story = {
  ...CanAsk,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
