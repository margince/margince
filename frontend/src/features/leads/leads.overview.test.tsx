/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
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
import { lead as base } from "./leads.testkit";
import { timeline } from "./leadtimeline.testkit";

const reason = "The buyer asked for a quote.";
const reviewed: Lead = {
  ...base,
  status: "engaged",
  assessment_status: "review",
  lead_intent: "buyer",
  assessment_reason: reason,
  last_inbound_id: "m1",
};

beforeEach(() => {
  installFetchStub({
    "GET /me": meRoute({ lead: ["read"], activity: ["read"] }),
    "GET /lead-disqualify-reasons": () => jsonResponse({ data: [] }),
  });
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function Pane({ lead }: Readonly<{ lead: Lead }>) {
  const writer = useLeadPatch(lead, lead.id, () => undefined);
  return (
    <LeadOverviewPane
      lead={lead}
      id={lead.id}
      writer={writer}
      promotion={{ outcome: "unknown", pending: false, failed: false }}
      terminalReasonId="lead-terminal"
      thread={timeline([])}
      asOf="2026-06-06T15:00:00Z"
      onOpenEmail={() => undefined}
    />
  );
}

const show = (lead: Lead) =>
  render(
    <StoryProviders>
      <Pane lead={lead} />
    </StoryProviders>,
  );

it("says the review's reason once, in the Focus card", async () => {
  show(reviewed);
  const said = await screen.findAllByText(reason, { exact: false });
  expect(said).toHaveLength(1);
  expect(said[0].closest(".focus-card")).not.toBeNull();
});

it("keeps the reason on the inquiry where the Focus card says how the lead ended", async () => {
  show({ ...reviewed, status: "disqualified" });
  const said = await screen.findAllByText(reason);
  expect(said).toHaveLength(1);
  expect(said[0].closest(".focus-card")).toBeNull();
});

it("keeps the reason on an inquiry card that stands alone", async () => {
  render(
    <StoryProviders>
      <LeadInquiryCard
        lead={reviewed}
        thread={timeline([])}
        onOpenEmail={() => undefined}
      />
    </StoryProviders>,
  );
  expect(await screen.findByText(reason)).toBeTruthy();
});
