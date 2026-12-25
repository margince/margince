// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { taskRow } from "../../testing/home.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { MeetingRow } from "./brief.schedule";

const START = "2026-12-11T10:00:00Z";

const meta: Meta<typeof MeetingRow> = {
  title: "Shell/Home/Meeting row",
  component: MeetingRow,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  args: {
    started: false,
    item: {
      ...taskRow("m-1", "Rollout review"),
      source: "meeting",
      due_at: START,
      contact: {
        id: "c1",
        label: "Ana Kessler",
        employer: { company_id: "co1", company_name: "Kessler Maschinenbau" },
      },
    },
  },
};
export default meta;
type Story = StoryObj<typeof MeetingRow>;

export const LaterToday: Story = {};

/** The next meeting counts down and offers its brief. */
export const Next: Story = {
  args: {
    countdownFrom: Date.parse(START) - 25 * 60_000,
    onOpenMeeting: () => {},
    onPrepare: () => {},
  },
};
