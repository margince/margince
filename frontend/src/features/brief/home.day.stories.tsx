// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { HomeDeals } from "../../lib/homedeals";
import { meetingRow } from "../../testing/brief.fixtures";
import {
  dealRow,
  homeDeals,
  leadRow,
  taskRow,
  withLeads,
} from "../../testing/home.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { HomeDay } from "./home.day";
import "./home.css";

// The marks are placed against the reader's clock, so the day and the read it
// came from are built around one reading of now.
const NOW = Date.now();
const at = (hours: number) => new Date(NOW + hours * 3_600_000).toISOString();

const meeting = (id: string, title: string, hours: number) => ({
  ...meetingRow(id, false, at(hours)),
  title,
});

const busy: HomeDeals = withLeads(
  homeDeals(
    [
      dealRow("call", "act_now", {
        name: "Pilot rollout",
        due: { at: at(1), has_time: true, owner: "seller" },
        action: {
          kind: "call",
          label: { verb: "Call", object: "Ruth Keller" },
        },
      }),
      dealRow("late", "act_now", {
        name: "Framework agreement",
        due: { at: at(-26), has_time: false, owner: "seller" },
        action: {
          kind: "email",
          label: { verb: "Email", object: "Jonas Wild" },
        },
      }),
      dealRow("buyer", "waiting", {
        name: "Quarterly audit",
        due: { at: at(4), has_time: true, owner: "buyer" },
      }),
    ],
    [
      {
        ...taskRow("t1", "Send the signed order form"),
        due_at: at(2.5),
        due_has_time: true,
        due_group: "today",
      },
      {
        ...taskRow("t2", "Log notes from the site visit"),
        due_at: at(6),
        due_has_time: false,
        due_group: "today",
      },
    ],
    {
      as_of: at(0),
      meetings: [
        meeting("m1", "Rollout planning with the treasury team", 3),
        meeting("m2", "Cutover review", 6),
      ],
    },
  ),
  [
    leadRow("l1", {
      name: "Carla Brandt",
      state: "attempt_due",
      reply: undefined,
      next_attempt: { at: at(0.5), has_time: false, subject: null },
    }),
  ],
);

const meta: Meta<typeof HomeDay> = {
  title: "Shell/Home/Your day",
  component: HomeDay,
  args: { data: busy, pending: false },
  parameters: { layout: "padded" },
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({}) });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof meta>;

export const Busy: Story = {};

export const Empty: Story = { args: { data: homeDeals() } };

export const Loading: Story = { args: { data: undefined, pending: true } };

export const Phone: Story = {
  globals: { viewport: { value: "phone" } },
};
