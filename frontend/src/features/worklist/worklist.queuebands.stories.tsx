// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { NO_PICKS } from "./worklist.bulkdone";
import { row } from "./worklist.fixtures";
import type { WorklistItem } from "./worklist.queries";
import { TodayRows } from "./worklist.queue";

// Today in groups: the server's bands, and after Now the mails we sent that
// wait for an answer.

const meta: Meta<typeof TodayRows> = {
  title: "Records/Worklist/Today groups",
  component: TodayRows,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({}) });
      return (
        <StoryProviders>
          <div className="worklist">
            <Story />
          </div>
        </StoryProviders>
      );
    },
  ],
  args: {
    hasMore: false,
    rows: {
      owner: "",
      onOpenEmail: () => undefined,
      onView: () => undefined,
      picks: NO_PICKS,
    },
  },
};
export default meta;

type Story = StoryObj<typeof TodayRows>;

const task = (id: string, title: string, band: WorklistItem["band"]) =>
  row({ id, title, band, actions: ["complete"], version: 1 });

const waits = row({
  id: "mail",
  source: "awaiting_reply",
  title: "Vertretung während Urlaub",
  band: "now",
  occurred_at: "2026-08-20T09:00:00Z",
  contact: { id: "c-1", label: "Stephen Lynch" },
  dispositions: ["handled", "snooze"],
});

const items = [
  task("a", "Send the retrofit quote", "now"),
  waits,
  task("b", "Answer the Weber thread", "now"),
  task("c", "Call the architect", "keep_momentum"),
  task("d", "Prepare the phase-two figures", "build_pipeline"),
];

export const Groups: Story = { args: { items } };
export const GroupsDark: Story = {
  args: { items },
  globals: { theme: "dark" },
};
export const GroupsPhone: Story = {
  args: { items },
  globals: { viewport: { value: "phone" } },
};

// More of the last band, and of the mails, may load, so both counts are floors.
export const MoreToLoad: Story = { args: { items, hasMore: true } };
