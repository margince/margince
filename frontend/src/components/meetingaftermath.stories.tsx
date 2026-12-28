// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn } from "storybook/test";
import type { components } from "../api/schema";
import { ToastProvider } from "../design-system/toast";
import { meFixture } from "../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../testing/story-utils";
import { MeetingAftermath, MeetingFollowUp } from "./meetingaftermath";

type Activity = components["schemas"]["Activity"];

const DISCOVERY: Activity = {
  id: "meeting",
  kind: "meeting",
  occurred_precision: "instant",
  is_done: false,
  offers_email: true,
  subject: "Discovery call",
  version: 4,
  source: "manual",
  captured_by: "human",
  occurred_at: "2026-06-04T08:00:00Z",
  created_at: "2026-06-04T08:00:00Z",
  updated_at: "2026-06-04T08:00:00Z",
};

const meta: Meta<typeof MeetingAftermath> = {
  title: "Records/Meeting next step",
  component: MeetingAftermath,
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": () => jsonResponse(meFixture()) });
      return (
        <StoryProviders>
          <ToastProvider>
            <Story />
          </ToastProvider>
        </StoryProviders>
      );
    },
  ],
  args: {
    activity: DISCOVERY,
    writeTo: fn(),
  },
};
export default meta;
type Story = StoryObj<typeof meta>;
export const Cancelled: Story = { args: { status: "canceled" } };
export const NoShow: Story = { args: { status: "no_show" } };

/** The same next step, asked on the record's own row after the answer. */
export const OnTheRowCanceled: StoryObj<typeof MeetingFollowUp> = {
  render: () => (
    <MeetingFollowUp
      activity={{ ...DISCOVERY, meeting_status: "canceled" }}
      status="canceled"
      invalidateKeys={[]}
      onDone={fn()}
    />
  ),
};

export const OnTheRowNoShow: StoryObj<typeof MeetingFollowUp> = {
  render: () => (
    <MeetingFollowUp
      activity={{ ...DISCOVERY, meeting_status: "no_show" }}
      status="no_show"
      invalidateKeys={[]}
      onDone={fn()}
    />
  ),
};
