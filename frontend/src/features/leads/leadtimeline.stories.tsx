// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import type { RecordTimeline } from "../../design-system/recordtimeline";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import type { Lead } from "./leads";
import { LeadHistoryTimeline } from "./leadtimeline";

// The lead's dated line at the head of its History tab.

type Activity = components["schemas"]["Activity"];

const meta: Meta = {
  title: "Records/Leads/History timeline",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const lead: Lead = {
  id: "l-1",
  full_name: "Jonas Petersen",
  email: "jonas@nordwind.example",
  status: "contacted",
  score: 35,
  source: "manual",
  captured_by: "human:u-1",
  writable: true,
  version: 1,
  first_response_at: "2026-06-02T09:00:00Z",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-02T09:00:00Z",
};

const call: Activity = {
  id: "a-call",
  kind: "call",
  subject: "Intro call",
  occurred_at: "2026-06-02T09:00:00Z",
  occurred_precision: "instant",
  offers_email: false,
  source: "manual",
  captured_by: "human:u-1",
  is_done: true,
  created_at: "2026-06-02T09:00:00Z",
  updated_at: "2026-06-02T09:00:00Z",
};

function thread(activities: Activity[]): RecordTimeline {
  return {
    activities,
    hasNextPage: false,
    isFetchingNextPage: false,
    fetchNextPage: () => undefined,
    isPending: false,
    isSuccess: true,
    isError: false,
    refetch: () => undefined,
  };
}

function timeline(activities: Activity[]) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ lead: ["read"] }),
      "GET /activities/latest-inbound": () => jsonResponse({ data: [] }),
    });
    return (
      <StoryProviders>
        <LeadHistoryTimeline
          lead={lead}
          thread={thread(activities)}
          asOf="2026-06-06T15:00:00Z"
        />
      </StoryProviders>
    );
  };
}

/** How the lead arrived and was answered, with the call it logged. */
export const WithACall: Story = { render: timeline([call]) };
