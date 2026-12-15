/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { installComposeClock, pressSend } from "../../testing/compose.testkit";
import {
  composer,
  jsonResponse,
  render,
  SAVED,
  stubRoutes,
} from "./compose-saveddraft.testkit";

const REFUSAL = {
  address: "buyer@acme.test",
  reason_code: "deal_not_requested",
  category: "active_deal_followup",
};

beforeEach(installComposeClock);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it("puts an AI draft back with its disclosure", async () => {
  stubRoutes({
    "GET /mail-drafts": () =>
      jsonResponse({
        ...SAVED,
        editor_state: {
          intent: "Ask about the seat count",
          ai_generated: true,
          ai_disclosure: "Drafted with AI assistance. Review before sending.",
          served_body: SAVED.body,
        },
      }),
  });
  render(composer(vi.fn()));
  await screen.findByText(englishCopy["compose.savedDraftRestored"]);
  expect(
    await screen.findByRole("heading", {
      name: englishCopy["compose.aiDisclosureTitle"],
    }),
  ).toBeTruthy();
});

it("opens a restored draft on the mailbox it was written from, and sends from it", async () => {
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  const chosen = "018f3a1b-0000-7000-8000-0000000000c2";
  const sent = stubRoutes({
    "GET /mail-drafts": () =>
      jsonResponse({
        ...SAVED,
        communication_context: "requested_followup",
        from_connection_id: chosen,
      }),
    "POST /emails": () => jsonResponse({ id: "act-9" }, 202),
    "GET /connectors": () =>
      jsonResponse({
        data: [
          {
            id: "018f3a1b-0000-7000-8000-0000000000c1",
            provider: "gmail",
            status: "connected",
            scopes: ["https://www.googleapis.com/auth/gmail.send"],
            account_label: "rep@first.test",
          },
          {
            id: chosen,
            provider: "gmail",
            status: "connected",
            scopes: ["https://www.googleapis.com/auth/gmail.send"],
            account_label: "rep@second.test",
          },
        ],
      }),
  });
  render(composer(vi.fn()));
  await screen.findByText(englishCopy["compose.savedDraftRestored"]);
  const from = await screen.findByRole("combobox", {
    name: englishCopy["compose.from.label"],
  });
  expect(from.textContent).toContain("rep@second.test");
  await pressSend(user);
  await vi.waitFor(() => {
    const send = sent.find((call) => call.key === "POST /emails");
    expect(send?.body).toMatchObject({ from_connection_id: chosen });
  });
});

it("puts back the deal a draft was about, and leaves the engine to answer at Send", async () => {
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  const sent = stubRoutes({
    "GET /mail-drafts": () =>
      jsonResponse({
        ...SAVED,
        communication_context: "active_deal_followup",
        editor_state: {
          filing: [{ anchor_type: "deal", anchor_id: "deal-scope" }],
        },
      }),
    "GET /contacts/p-1/360": () =>
      jsonResponse({
        as_of: "2026-09-20T09:05:00Z",
        sections_omitted: [],
        contact: { id: "p-1", full_name: "Buyer" },
        deal_roles: {
          data: [
            {
              relationship_id: "seat-scope",
              deal_id: "deal-scope",
              deal_title: "Seat expansion",
              deal_status: "open",
              seat_current: true,
              role: "champion",
            },
          ],
          page: { has_more: false },
        },
      }),
    "POST /emails": () =>
      jsonResponse(
        {
          code: "consent_not_granted",
          title: "Conflict",
          status: 409,
          details: {
            review_id: "01a0aaaa-bbbb-7ccc-8ddd-eeeeffff0003",
            available_actions: [],
            refusals: [REFUSAL],
            review: {
              id: "01a0aaaa-bbbb-7ccc-8ddd-eeeeffff0003",
              state: "needs_context",
              reason_code: "deal_not_requested",
              refusals: [REFUSAL],
            },
          },
        },
        409,
      ),
  });
  render(composer(vi.fn()));
  await screen.findByText(englishCopy["compose.savedDraftRestored"]);
  const deal = await screen.findByRole("combobox", {
    name: englishCopy["compose.aboutDeal"],
  });
  expect(deal.textContent).toContain("Seat expansion");
  expect(sent.some((call) => call.key === "POST /emails")).toBe(false);
  await pressSend(user);
  expect(
    await screen.findByText(
      /Nothing shows buyer@acme.test asked about this deal\./,
    ),
  ).toBeTruthy();
});

it("restores a chosen time as an unscheduled draft", async () => {
  const sent = stubRoutes({
    "GET /mail-drafts": () =>
      jsonResponse({
        ...SAVED,
        scheduled_at: "2026-11-20T09:00:00Z",
        scheduled_tz: "Europe/Berlin",
      }),
  });
  render(composer(vi.fn()));
  await screen.findByText(englishCopy["compose.savedDraftRestored"]);
  expect(await screen.findByText(/^Not scheduled\. Chosen time:/)).toBeTruthy();
  expect(screen.queryByText(/^Sends /)).toBeNull();
  expect(sent.filter((call) => call.key === "POST /emails")).toHaveLength(0);
});
