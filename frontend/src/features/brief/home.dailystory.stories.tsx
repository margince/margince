// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { dealRow, leadRow, taskRow } from "../../testing/home.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealStory, LeadStory, OtherStory } from "./home.dailystory";
import "./home.css";

// One queue entry at each size the Daily prints it: the lead, a story under
// it, and a brief in a side column. A finished story folds away.
const meta: Meta = {
  title: "Shell/Home/Daily stories",
  parameters: { layout: "padded" },
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({}) });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ maxInlineSize: "40rem" }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj;

const pilot = dealRow("a", "act_now", {
  name: "Pilot rollout",
  action: { kind: "call", label: { verb: "Call", object: "Ruth Keller" } },
});

export const Lead: Story = {
  render: () => <DealStory row={pilot} size="lead" onOpenActivity={() => {}} />,
};

export const Secondary: Story = {
  render: () => (
    <LeadStory
      row={leadRow("l1", { name: "Jonas Keller", company: "Keller Logistik" })}
      size="secondary"
    />
  ),
};

export const Brief: Story = {
  render: () => (
    <OtherStory
      item={taskRow("t1", "Send the signed order form")}
      size="brief"
    />
  ),
};

export const Finished: Story = {
  render: () => (
    <DealStory
      row={pilot}
      size="secondary"
      finished
      onOpenActivity={() => {}}
    />
  ),
};
