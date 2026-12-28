/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { leadRow } from "../../testing/home.fixtures";
import { meFixture } from "../../testing/mefixture";
import { LeadFocus, LeadMore } from "./home.leadfocus";
import type { HomeLeadRow } from "./homeleadrow";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const WROTE = "2026-08-30T18:20:00Z";

function show(over: Partial<HomeLeadRow>) {
  const calls = stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: { lead: ["read"] } })),
    "GET /activities/mail": () =>
      jsonResponse({
        id: "mail",
        kind: "email",
        body: "Do you have time for a demo?",
        version: 1,
        occurred_at: WROTE,
        occurred_precision: "instant",
        links: [],
        source: "import",
        is_done: false,
      }),
  });
  const lead = leadRow("l1", {
    name: "Mareike Kessler",
    last_inbound_id: "mail",
    last_inbound_at: WROTE,
    ...over,
  });
  const entry = { kind: "lead", key: "lead:l1", lead } as const;
  render(
    <>
      <LeadFocus entry={entry} onDial={() => {}} />
      <LeadMore entry={entry} />
    </>,
  );
  return calls;
}

it("opens the message of a lead who waits for our reply, before the verbs", async () => {
  show({});
  const words = await screen.findByText("Do you have time for a demo?");
  const reply = screen.getByRole("button", { name: /^Reply/ });
  expect(
    words.compareDocumentPosition(reply) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  expect(screen.getByRole("region", { name: "Mareike wrote" })).toBeTruthy();
  expect(screen.queryByText(en["lead.inquiryMessage"])).toBeNull();
});

it("says once how long an unassessed lead has waited, and folds our own due date", async () => {
  show({
    reply: undefined,
    last_inbound_at: new Date(Date.now() - 5 * 86_400_000).toISOString(),
    next_attempt: {
      at: "2026-08-20T08:00:00Z",
      has_time: false,
      subject: "Follow up with the new lead",
      subject_by_system: true,
    },
  });
  const wait = await screen.findByText("Waiting 5 days for a first reply");
  expect(wait.hasAttribute("data-late")).toBe(true);
  expect(document.querySelector("[data-voice]")).toBeNull();
  expect(screen.getByText(/^Due 20.Aug/).closest("details")).not.toBeNull();
  expect(screen.queryByText("Follow up with the new lead")).toBeNull();
});

it("keeps what Margince read in the message as the bubble under the wait", async () => {
  show({
    state: "answered",
    wrote_again: true,
    reply: undefined,
    assessment_reason: "Asks for a demo this week.",
  });
  await screen.findByText(/^Waiting for \d/);
  const bubbles = document.querySelectorAll("[data-voice]");
  expect(bubbles).toHaveLength(1);
  expect(bubbles[0]?.textContent).toContain("Asks for a demo");
});

it("folds an older message once the next step is ours, and asks for nothing until it opens", async () => {
  const calls = show({
    state: "attempt_due",
    reply: undefined,
    next_attempt: { at: "2026-08-20T08:00:00Z", has_time: false },
  });
  expect(await screen.findByText(en["lead.inquiryMessage"])).toBeTruthy();
  expect(calls.some((call) => call.path.startsWith("/activities"))).toBe(false);
  expect(document.querySelector(".work-detail-due")?.textContent).toMatch(
    /^Due 20.Aug.*days late$/,
  );
});
