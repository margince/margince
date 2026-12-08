// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn } from "storybook/test";
import { StoryProviders } from "../../testing/story-utils";
import { SearchPanel } from "./searchpanel";

const meta: Meta<typeof SearchPanel> = {
  title: "Records/Search panel",
  component: SearchPanel,
  render: (args) => (
    <StoryProviders>
      <div className="search-wrap">
        <SearchPanel {...args} />
      </div>
    </StoryProviders>
  ),
  args: {
    q: "acme",
    onOpen: fn(),
    hits: [
      { type: "contact", id: "p1", title: "Dana Buyer", score: 0.91 },
      { type: "company", id: "o1", title: "Acme GmbH", score: 0.88 },
      {
        type: "company",
        id: "o2",
        title: "Brandt GmbH",
        is_partner: true,
        score: 0.6,
      },
      {
        type: "project",
        id: "j1",
        title: "Acme rollout",
        snippet: "ACME-CRM · Acme GmbH",
        score: 0.7,
      },
      { type: "tag", id: "t1", title: "Key account", carried_by: 7 },
    ],
  },
};
export default meta;
type Story = StoryObj<typeof SearchPanel>;

export const Grouped: Story = {};
export const WithShowAll: Story = {
  args: { more: { types: ["company"], onNarrow: fn() } },
};
export const GroupedDark: Story = { globals: { theme: "dark" } };
