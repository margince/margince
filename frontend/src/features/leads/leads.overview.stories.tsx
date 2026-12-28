// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { RecordTimeline } from "../../design-system/recordtimeline";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { LeadInquiryCard } from "./leadcards";
import type { Lead } from "./leads";
import { LeadOverviewPane } from "./leads.overview";
import { useLeadPatch } from "./leads.patch";
import { SIGNAL_CATALOG } from "./leadsignals.fixture";

// The lead's Overview: the Focus card on top, then the score, what we know,
// the inquiry and the qualify preview.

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

function Pane({ lead: shown = lead }: Readonly<{ lead?: Lead }>) {
  const writer = useLeadPatch(shown, shown.id, () => undefined);
  return (
    <LeadOverviewPane
      lead={shown}
      id={shown.id}
      writer={writer}
      promotion={{ outcome: "unknown", pending: false, failed: false }}
      terminalReasonId="lead-terminal"
      thread={thread}
      asOf="2026-06-06T15:00:00Z"
      onOpenEmail={() => undefined}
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
        name: new RegExp(en["lead.focus.noTouch"]),
      }),
    ).toBeVisible();
  },
};

// A colleague's lead: the score and its factors stay, the override does not.
export const ViewOnly: Story = {
  render: () => {
    installFetchStub({
      "GET /leads/l-1/manual-signals": () => jsonResponse({ data: [] }),
      "GET /lead-signal-catalog": () => jsonResponse(SIGNAL_CATALOG),
      "GET /me": meRoute({ lead: ["read", "update"], activity: ["read"] }),
      "GET /lead-disqualify-reasons": () => jsonResponse({ data: [] }),
    });
    return (
      <StoryProviders>
        <Pane
          lead={{
            ...lead,
            writable: false,
            score_override_reason: "Met the buyer at the fair",
            score_computed: 20,
          }}
        />
      </StoryProviders>
    );
  },
};

const reason = "The buyer asked for a quote on twelve vans.";

const inquiry = {
  id: "m1",
  kind: "email",
  direction: "inbound",
  subject: "Quote for twelve vans",
  body: "Could you send us a quote?",
  occurred_at: "2026-06-05T08:00:00Z",
};

/** With no Focus card beside it, the inquiry card says the reason over the message. */
export const InquiryWithReason: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ lead: ["read"], activity: ["read"] }),
      "GET /activities/m1": () => jsonResponse(inquiry),
    });
    return (
      <StoryProviders>
        <LeadInquiryCard
          lead={{
            ...lead,
            assessment_reason: reason,
            last_inbound_id: "m1",
            last_inbound_at: "2026-06-05T08:00:00Z",
          }}
          thread={thread}
          onOpenEmail={() => undefined}
        />
      </StoryProviders>
    );
  },
};

/** The review's reason stands in the Focus card alone; the inquiry card keeps the message. */
export const ReviewedInquiry: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ lead: ["read", "update"], activity: ["read"] }),
      "GET /lead-disqualify-reasons": () => jsonResponse({ data: [] }),
      "GET /activities/m1": () => jsonResponse(inquiry),
    });
    return (
      <StoryProviders>
        <Pane
          lead={{
            ...lead,
            status: "engaged",
            lead_intent: "buyer",
            assessment_status: "review",
            assessment_reason: reason,
            last_inbound_id: "m1",
            last_inbound_at: "2026-06-05T08:00:00Z",
          }}
        />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the reason is said once on the pane
    await expect(
      await within(canvasElement).findAllByText(reason, { exact: false }),
    ).toHaveLength(1);
  },
};
