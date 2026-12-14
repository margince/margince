// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { browserZone } from "../../format/timezone";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { HomeFocus, HomeNothingDue } from "./home.focus";
import { buildQueue } from "./home.queue";
import { HomeQueueList } from "./home.queuelist";
import "./home.css";
import "./home.drawer.css";

// The queue drawer's two halves: the queue on the left and the focus panel on
// the right, and the empty states. The drawer reads nothing of its own.
const meta: Meta = {
  title: "Shell/Home/Drawer",
  parameters: { layout: "fullscreen" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj;

const NOW = Date.parse("2026-12-11T09:12:00Z");
const day = homeDeals(
  [
    dealRow("a", "act_now", { name: "Pilot rollout" }),
    dealRow("b", "review", { name: "Quarterly audit", rank: 2 }),
    dealRow("c", "suggested", { name: "Framework agreement", rank: 3 }),
  ],
  [taskRow("t1", "Send the signed order form")],
);

function Drawer() {
  const entries = buildQueue(day, NOW, "en", browserZone());
  const [key, setKey] = useState(entries[0]?.key);
  const entry = entries.find((e) => e.key === key);
  return (
    <div className="home-drawer">
      <HomeQueueList
        entries={entries}
        selectedKey={key}
        onPick={(e) => setKey(e.key)}
        now={NOW}
      />
      <section className="home-focus">
        {entry && (
          <HomeFocus
            entry={entry}
            onBack={() => {}}
            onOpenTask={() => {}}
            onOpenItem={() => {}}
          />
        )}
      </section>
    </div>
  );
}

export const QueueAndFocus: Story = { render: () => <Drawer /> };

export const AllClear: Story = {
  render: () => <HomeNothingDue next={undefined} answered />,
};

export const NothingDueNow: Story = {
  render: () => (
    <HomeNothingDue
      next={{
        at: "2026-12-12T09:00:00Z",
        deal: dealRow("c", "scheduled", { name: "Quarterly audit" }),
      }}
      answered
    />
  ),
};
