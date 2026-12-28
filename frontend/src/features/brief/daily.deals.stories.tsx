// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { HomeDealRow } from "../../lib/homedeals";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DailyDeals } from "./daily.deals";

const made = { made_by: "rule", made_at: "2026-12-16T05:00:00Z" } as const;

const cites = (
  id: string,
  name: string,
  text: string,
  source: Partial<HomeDealRow["source"]> = {},
) =>
  dealRow(id, "act_now", {
    name,
    sentence: { ...made, text },
    source: {
      kind: "request",
      activity_kind: "email",
      at: "2026-12-15T09:12:00Z",
      ...source,
    },
  });

const typical = cites(
  "typical",
  "Warehouse rollout, phase 2",
  "The buyer asked for a new delivery date.",
  { excerpt: "Can you move the second delivery to the week of 18 January?" },
);
const german = cites(
  "german",
  "Rahmenvertrag Instandhaltung",
  "The buyer shows readiness to buy.",
  {
    excerpt:
      "Die Geschäftsführung hat die Rahmenvereinbarung freigegeben, bitte senden Sie uns die Auftragsbestätigung bis Freitag…",
  },
);
const none = cites(
  "none",
  "Support renewal, year 3",
  "The buyer asked for a call.",
);
const unbroken = cites(
  "unbroken",
  "Data platform review",
  "The buyer sent a link.",
  { excerpt: `https://files.example.com/${"a1b2c3d4".repeat(11)}` },
);

const meta: Meta<typeof DailyDeals> = {
  title: "Shell/Home/Deal list",
  component: DailyDeals,
  parameters: { layout: "padded" },
  args: {
    data: homeDeals([typical, german, none]),
    read: { pending: false, refreshFailed: false, onRetry: () => {} },
  },
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({ deal: ["read"] }) });
  },
  render: (args) => (
    <StoryProviders>
      <div className="daily">
        <DailyDeals {...args} />
      </div>
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof DailyDeals>;

/** A row with a passage, one with a long German passage and one with none. */
export const QuotesTheSource: Story = {};

export const QuotesTheSourceOnAPhone: Story = {
  args: { data: homeDeals([typical, german, none, unbroken]) },
  globals: { viewport: { value: "phone" } },
};
