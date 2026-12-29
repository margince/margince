/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ViewOnly } from "../../components/viewonly";
import { takesPress } from "../../design-system/pressable";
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

// With the page's head sentence beside it, as the lead's screen draws it.
const show = (lead: Lead) =>
  render(
    <StoryProviders>
      <ViewOnly kind="lead" record={lead} name="Jonas" reasonId="view-only" />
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

const byHand: Lead = {
  ...base,
  score: 90,
  score_override_reason: "Strong buying signal",
  score_computed: 72,
};

const mayEditLeads = () =>
  installFetchStub({
    "GET /me": meRoute({ lead: ["read", "update"] }),
    "GET /lead-disqualify-reasons": () => jsonResponse({ data: [] }),
  });

it.each([
  ["Override score", base, en["lead.overrideScore"]],
  ["Clear override", byHand, en["lead.clearOverride"]],
  ["Add to the score", base, en["lead.card.knowAdd"]],
])("offers %s on the reader's own lead", async (_verb, lead, name) => {
  mayEditLeads();
  show({ ...lead, writable: true });
  expect(takesPress(await screen.findByRole("button", { name }))).toBe(true);
});

it.each([
  ["Override score", base, en["lead.overrideScore"]],
  ["Clear override", byHand, en["lead.clearOverride"]],
  ["Add to the score", base, en["lead.card.knowAdd"]],
])(
  "keeps the score and leaves %s out on a colleague's lead",
  async (_verb, lead, name) => {
    mayEditLeads();
    show({ ...lead, writable: false });
    expect(await screen.findByText(en["lead.notYoursToChange"])).toBeTruthy();
    expect(
      screen.getByRole("heading", { name: en["lead.card.score"] }),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name })).toBeNull();
  },
);

it("keeps Clear override on a closed lead, refused by the page's sentence", async () => {
  mayEditLeads();
  show({
    ...byHand,
    status: "disqualified",
    archived_at: "2026-07-13T00:00:00Z",
  });
  const clear = await screen.findByRole("button", {
    name: en["lead.clearOverride"],
  });
  expect(clear).toHaveAttribute("aria-disabled", "true");
  expect(clear.getAttribute("aria-describedby")).toBe("lead-terminal");
});
