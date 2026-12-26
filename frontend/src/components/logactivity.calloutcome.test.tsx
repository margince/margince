/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../i18n/en";
import { LogActivity } from "./logactivity";
import {
  type Captured,
  jsonResponse,
  render,
  stubApi,
} from "./logactivity.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const waiting = { id: "l1", status: "new", reply_due: true, version: 1 };

async function openCallOn(lead: object) {
  const captured: Captured[] = [];
  stubApi({ "GET /leads/l1": () => jsonResponse(lead) }, captured);
  render(<LogActivity entityType="lead" entityId="l1" askedKind="call" />);
  await waitFor(() =>
    expect(captured.map((entry) => entry.key)).toContain("GET /leads/l1"),
  );
}

const pick = (key: keyof typeof en) =>
  userEvent.click(screen.getByRole("radio", { name: en[key] }));

it("says under each outcome what it does to a lead that waits for a reply", async () => {
  await openCallOn(waiting);
  await screen.findByText(en["log.callOutcomeAnswers"]);

  for (const stays of [
    "not_reached",
    "voicemail",
    "call_back_later",
  ] as const) {
    await pick(`activity.callOutcome.${stays}`);
    expect(screen.getByRole("status").textContent).toBe(
      en["log.callOutcomeReplyStays"],
    );
  }
  for (const answers of ["reached", "put_through"] as const) {
    await pick(`activity.callOutcome.${answers}`);
    expect(screen.getByRole("status").textContent).toBe("");
  }
});

it.each([
  ["owes no reply", { ...waiting, reply_due: false }],
  [
    "wrote again after a first reply",
    { ...waiting, first_response_at: "2026-07-06T08:00:00Z" },
  ],
  ["is no buyer", { ...waiting, lead_intent: "vendor" }],
])("says nothing on a lead that %s", async (_, lead) => {
  await openCallOn(lead);
  // An answer picked after the read settled redraws the field with the lead in hand.
  await pick("activity.callOutcome.voicemail");
  expect(screen.queryByText(en["log.callOutcomeReplyStays"])).toBeNull();
  expect(screen.queryByText(en["log.callOutcomeAnswers"])).toBeNull();
});

it.each(["contact", "company", "deal"] as const)(
  "reads no lead and says nothing on a %s",
  async (entityType) => {
    const captured: Captured[] = [];
    stubApi({}, captured);
    render(
      <LogActivity entityType={entityType} entityId="r1" askedKind="call" />,
    );
    await pick("activity.callOutcome.voicemail");
    expect(screen.queryByText(en["log.callOutcomeReplyStays"])).toBeNull();
    expect(captured.map((entry) => entry.key)).not.toContain("GET /leads/r1");
  },
);
