// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../../api/schema";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { CommitteeBoard } from "./summary.board";

type Coverage = components["schemas"]["CompanyCoverage"];

const twoDeals = {
  as_of: "2026-08-31T09:00:00Z",
  summary: {
    contacts_total: 26,
    waiting: 0,
    answered: 2,
    no_reply: 1,
    untried: 23,
    lapsed: 0,
  },
  deals: [
    { deal_id: "d-1", name: "Retrofit 2026" },
    { deal_id: "d-2", name: "Fleet 2027" },
  ],
  selected_deal_id: "d-1",
  completeness: { committee_read: true },
  committee: {
    seats: [
      {
        contact_id: "p-2",
        full_name: "Philipp Königs",
        role: "economic_buyer",
        engagement: "untried",
      },
    ],
    gaps: ["champion"],
    unlisted_seats: 0,
  },
} as Coverage;

const meta = {
  title: "Records/Company 360/Contacts/Committee board",
  component: CommitteeBoard,
  parameters: { layout: "padded" },
  args: {
    coverage: twoDeals,
    accountName: "Brandt GmbH",
    companyId: "o-1",
    onDeal: () => {},
  },
  render: (args) => {
    installFetchStub({
      "GET /me": meRoute({ company: ["read"], contact: ["read"] }),
    });
    return (
      <StoryProviders>
        <CommitteeBoard {...args} />
      </StoryProviders>
    );
  },
} satisfies Meta<typeof CommitteeBoard>;

export default meta;
type Story = StoryObj<typeof meta>;

/** Two open deals: the picker beside the view switch chooses whose committee it reads. */
export const TwoOpenDeals: Story = {};
