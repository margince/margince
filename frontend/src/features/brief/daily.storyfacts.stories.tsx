// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { HomeDeals } from "../../lib/homedeals";
import { dealRow, homeDeals, leadRow } from "../../testing/home.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { DealsLate, DealsMore } from "./daily.deals.more";
import { LeadsDue } from "./daily.leads.more";
import { dailyFront } from "./daily.model";
import { DailyPriority } from "./daily.priority";
import { LeadFacts } from "./daily.storyfacts";
import { dealTasks } from "./daily.tasks";
import "./daily.css";

const deal = dealRow("fleet", "act_now", {
  name: "Fleet renewal",
  win_probability: 62,
  due: { owner: "seller", at: "2020-01-06T09:00:00Z", has_time: false },
});

const meta: Meta<typeof LeadFacts> = {
  title: "Shell/Home/Daily facts",
  component: LeadFacts,
  decorators: [
    (Story) => (
      <StoryProviders>
        <div className="daily">
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
  args: { deal },
};
export default meta;
type Story = StoryObj<typeof LeadFacts>;

/** The lead deal's stage, value and win chance. */
export const Facts: Story = {};

function BeforeReview({ data }: Readonly<{ data: HomeDeals }>) {
  return (
    <DailyPriority
      data={data}
      front={dailyFront(data, false, dealTasks(data, undefined))}
      pending={false}
      stale={false}
    />
  );
}

const unreviewed: Partial<HomeDeals> = {
  plan: { mode: "working", items: [] },
};

/** Before the first AI review the band says so, with the deal's own figures. */
export const DealBeforeTheFirstReview: Story = {
  render: () => <BeforeReview data={homeDeals([deal], [], unreviewed)} />,
};

/** The same band for a lead, with its potential. */
export const LeadBeforeTheFirstReview: Story = {
  render: () => (
    <BeforeReview
      data={homeDeals([], [], {
        ...unreviewed,
        leads: {
          rows: [leadRow("l-1", { score: 88, score_reason: "Asked twice" })],
        },
      })}
    />
  ),
};

/** Over the Deals page's rows: how many are overdue, or that none is. */
export const OverdueDeals: Story = {
  render: () => (
    <>
      <DealsLate rows={[deal, dealRow("audit", "waiting")]} now={Date.now()} />
      <DealsLate rows={[dealRow("audit", "waiting")]} now={Date.now()} />
    </>
  ),
};

/** Over the Leads page's cards: how many need the reader, or that none is due. */
export const LeadsDueToday: Story = {
  render: () => (
    <>
      <LeadsDue count={3} />
      <LeadsDue count={0} />
    </>
  ),
};

/** The reader's own deals past the fifth open in place too. */
export const OwnDealsHeldBack: Story = {
  render: () => (
    <DealsMore
      total={12}
      others={4}
      fold={{ open: false, toggle: () => {}, hidden: 6, mine: 2 }}
      controls="deals"
    />
  ),
};
