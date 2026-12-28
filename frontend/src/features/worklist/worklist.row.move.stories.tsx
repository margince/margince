// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { row } from "./worklist.fixtures";
import { PreparedMove } from "./worklist.row.move";

const TASK = "01a05500-0000-7000-8000-0000000000e9";

const DEAL = row({
  id: "01a05500-0000-7000-8000-0000000000d1",
  source: "deal_at_risk",
  category: "deals_at_risk",
  title: "Fleet renewal",
  subject: { type: "deal", id: "01a05500-0000-7000-8000-0000000000d2" },
  move: { action: "open_task", activity_id: TASK },
});

const meta: Meta<typeof PreparedMove> = {
  title: "Records/Worklist/Prepared step",
  component: PreparedMove,
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /me": meRoute({ activity: ["read", "create"] }),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
  args: { item: DEAL },
};
export default meta;
type Story = StoryObj<typeof PreparedMove>;

/** The press only opens a record, so it bears no mark of the model. */
export const OpensATask: Story = {};

/** The brief is written on arrival, which the mark says before the press. */
export const TheModelWrites: Story = {
  args: {
    item: row({
      id: "01a05500-0000-7000-8000-0000000000d3",
      source: "meeting",
      category: "tasks",
      title: "Rollout review",
      with_contact: "01a05500-0000-7000-8000-0000000000c1",
      move: {
        action: "open_meeting_brief",
        activity_id: "01a05500-0000-7000-8000-0000000000d3",
      },
    }),
  },
};

export const Refused: Story = {
  args: {
    item: {
      ...DEAL,
      move: {
        action: "open_task",
        activity_id: TASK,
        blocked_reason: "Your role cannot change this deal.",
      },
    },
  },
};
