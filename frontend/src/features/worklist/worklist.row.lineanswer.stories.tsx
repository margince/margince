// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { row } from "./worklist.fixtures";
import type { WorklistItem } from "./worklist.queries";
import { useLineAnswer } from "./worklist.row.lineanswer";

/** The one answer the row's line has room for. */
function LineAnswer({ item }: Readonly<{ item: WorklistItem }>) {
  return useLineAnswer(item, false).primary;
}

const meta: Meta<typeof LineAnswer> = {
  title: "Records/Worklist/Answer on the line",
  component: LineAnswer,
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /me": meRoute({ activity: ["read", "update"] }),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof LineAnswer>;

export const ANoticeIsMarkedRead: Story = {
  args: { item: row({ id: "n-1", source: "notice", category: "system" }) },
};

export const AHeldMeetingAsksItsOutcome: Story = {
  args: {
    item: row({
      id: "m-1",
      source: "meeting_outcome",
      category: "meetings",
      title: "Rollout review",
      occurred_at: "2026-12-10T09:00:00Z",
      actions: ["decide", "cancel"],
      subject: { type: "activity", id: "m-1", label: "Rollout review" },
    }),
  },
};
