// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { homeDeals, leadRow } from "../../testing/home.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { DealsMore } from "./daily.deals.more";
import { LeadsMore } from "./daily.leads.more";
import { DailyMoved } from "./daily.moved";
import "./daily.css";

const progress = ["Pilot rollout", "Support plan", "Fleet renewal", "Audit"];

const meta: Meta<typeof DailyMoved> = {
  title: "Shell/Home/Daily look back",
  component: DailyMoved,
  decorators: [
    (Story) => (
      <StoryProviders>
        <div className="daily">
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
  args: {
    data: homeDeals([], [], {
      progress: progress.map((record_name, n) => ({
        event_id: `moved-${n}`,
        record_type: "deal" as const,
        record_id: `deal-${n}`,
        record_name,
        occurred_at: `2026-08-2${n}T10:00:00Z`,
        kind: "advanced" as const,
        from_stage: "Scoping",
        to_stage: "Proposal",
      })),
    }),
  },
};
export default meta;
type Story = StoryObj<typeof DailyMoved>;

/** What the reader moved forward: the newest three, and the rest behind one press. */
export const MovedForward: Story = {
  play: async ({ canvasElement }) => {
    // state: the rows past the third, once opened
    const canvas = within(canvasElement);
    await expect(canvas.getAllByRole("listitem")).toHaveLength(3);
    await userEvent.click(canvas.getByRole("button"));
    await expect(canvas.getAllByRole("listitem")).toHaveLength(4);
  },
};

/** The way on beside the Leads title, with the leads that have no owner yet. */
export const LeadsWithoutOwner: Story = {
  render: () => (
    <LeadsMore
      full={false}
      rows={[leadRow("l-1", { unassigned: true }), leadRow("l-2")]}
    />
  ),
};

/** The ways on under the front page's deals: the others open in place, and all of them on their page. */
export const DealsHeldBack: Story = {
  render: () => (
    <DealsMore
      total={12}
      others={4}
      fold={{ open: false, toggle: () => {}, hidden: 2, mine: 0 }}
      controls="others"
    />
  ),
};
