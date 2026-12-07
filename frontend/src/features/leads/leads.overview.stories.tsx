// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { RecordTimeline } from "../../design-system/recordtimeline";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import type { Lead } from "./leads";
import { LeadOverviewPane } from "./leads.overview";
import { useLeadPatch } from "./leads.patch";

// The lead's Overview: the Focus card on top, then the score, what we know,
// the enquiry and the qualify preview. No Next bar and no standing sheet.

const meta: Meta = {
  title: "Records/Leads/Overview",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const lead: Lead = {
  id: "l-1",
  full_name: "Jonas Petersen",
  email: "jonas@nordwind.example",
  company_name: "Nordwind Logistik",
  status: "new",
  score: 35,
  source: "manual",
  captured_by: "human:u-1",
  writable: true,
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

const thread: RecordTimeline = {
  activities: [],
  hasNextPage: false,
  isFetchingNextPage: false,
  fetchNextPage: () => undefined,
  isPending: false,
  isSuccess: true,
  isError: false,
  refetch: () => undefined,
};

function Pane() {
  const writer = useLeadPatch(lead, lead.id, () => undefined);
  return (
    <LeadOverviewPane
      lead={lead}
      id={lead.id}
      writer={writer}
      promotion={{ outcome: "unknown", pending: false, failed: false }}
      terminalReasonId="lead-terminal"
      thread={thread}
      asOf="2026-06-06T15:00:00Z"
      onOpenEmail={() => undefined}
      onQualify={() => undefined}
      onEmail={() => undefined}
    />
  );
}

export const Default: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({
        lead: ["read", "update"],
        activity: ["read", "create"],
      }),
      "GET /lead-disqualify-reasons": () => jsonResponse({ data: [] }),
    });
    return (
      <StoryProviders>
        <Pane />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the Focus card heads the pane
    await expect(
      await within(canvasElement).findByRole("heading", {
        name: /No first touch/,
      }),
    ).toBeVisible();
  },
};
