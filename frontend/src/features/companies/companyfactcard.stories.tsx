// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { Panel } from "../../design-system/panel";
import { StoryProviders, stubWithSession } from "../../testing/story-utils";
import { SiteReadNotice } from "./companydeepread";
import {
  type FactFilter,
  FactsCard,
  FactsPending,
  useFactView,
} from "./companyfactcard";
import { IDLE_ACTS, SAMPLE_FACTS, siteRead } from "./companyfacts.fixtures";

type Shown = Readonly<{
  filter?: FactFilter;
  query?: string;
  facts?: typeof SAMPLE_FACTS;
  stopped?: boolean;
}>;

const STOPPED = (
  <SiteReadNotice
    report={siteRead({ status: "partial", stopped_reason: "budget" })}
  />
);

function Card({
  filter: first = "all",
  query: words = "",
  facts = SAMPLE_FACTS,
  stopped = false,
}: Shown) {
  const view = useFactView();
  const [filter, setFilter] = useState(first);
  const [query, setQuery] = useState(words);
  return (
    <div className="co-overview-stack">
      <Panel>
        <FactsCard
          facts={facts}
          notice={stopped && STOPPED}
          view={{ ...view, filter, setFilter, query, setQuery }}
          canEdit
          acts={IDLE_ACTS}
        />
      </Panel>
    </div>
  );
}

const meta: Meta<typeof Card> = {
  title: "Records/Company 360/Facts card",
  component: Card,
  render: (args) => {
    stubWithSession({}, {});
    return (
      <StoryProviders>
        <Card {...args} />
      </StoryProviders>
    );
  },
};
export default meta;
type Story = StoryObj<typeof Card>;

export const All: Story = {};
export const ToCheck: Story = { args: { filter: "check" } };
export const NothingToCheck: Story = {
  args: {
    filter: "check",
    facts: SAMPLE_FACTS.filter((fact) => fact.field === "product"),
  },
};
export const Confirmed: Story = { args: { filter: "confirmed" } };
export const SearchMatches: Story = { args: { query: "serv" } };
export const SearchFindsNothing: Story = { args: { query: "zzz" } };
/** The read's own news stands between the toolbar and the values. */
export const ReadStoppedEarly: Story = { args: { stopped: true } };
/** The read's news shows before the facts do. */
export const PendingAfterStoppedRead: Story = {
  render: () => (
    <StoryProviders>
      <div className="co-overview-stack">
        <Panel>
          <FactsPending notice={STOPPED} />
        </Panel>
      </div>
    </StoryProviders>
  ),
};
export const Pending: Story = {
  render: () => (
    <StoryProviders>
      <div className="co-overview-stack">
        <Panel>
          <FactsPending />
        </Panel>
      </div>
    </StoryProviders>
  ),
};
