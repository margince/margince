/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { homeDeals, leadRow, withLeads } from "../../testing/home.fixtures";
import { meFixture } from "../../testing/mefixture";
import { DailyLeads } from "./daily.leads";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const lead = leadRow("lead-1", { name: "Jonas Petersen" });

function show(writes: boolean) {
  const closed = vi.fn((_url: string) => jsonResponse({ id: lead.id }));
  stubApi({
    "GET /me": () =>
      jsonResponse(
        meFixture({
          rowScope: "all",
          allow: { lead: writes ? ["read", "update", "delete"] : ["read"] },
        }),
      ),
    "GET /lead-disqualify-reasons": () =>
      jsonResponse({
        data: [
          {
            id: "spam",
            active: true,
            label: "Duplicate or spam",
            label_key: "leadReasons.builtin.duplicate_or_spam",
          },
        ],
      }),
    [`DELETE /leads/${lead.id}`]: () => closed(lead.id),
  });
  render(
    <DailyLeads
      data={withLeads(homeDeals(), [lead])}
      read={{ pending: false, refreshFailed: false, onRetry: () => {} }}
    />,
  );
  return closed;
}

const card = () =>
  screen.getByRole("button", {
    name: /Jonas Petersen/,
    description: en["daily.priority.inquiry"],
  });

it("names the lead on Spam, beside the card's button and never inside it", async () => {
  const closed = show(true);
  const spam = await screen.findByRole("button", {
    name: "Mark Jonas Petersen as spam",
  });
  expect(card().contains(spam)).toBe(false);
  expect(card().closest(".daily-lead-shell")?.contains(spam)).toBe(true);
  await userEvent.setup().click(spam);
  await waitFor(() => expect(closed).toHaveBeenCalledOnce());
  expect(window.location.hash).toBe("");
});

it("opens the lead from the card", async () => {
  show(true);
  await userEvent.setup().click(card());
  expect(window.location.hash).toContain(lead.id);
});

it("keeps the source and the way in on a card without Spam", async () => {
  show(false);
  const shell = card().closest<HTMLElement>(".daily-lead-shell");
  if (!shell) throw new Error("the card is not drawn");
  expect(within(shell).getByText(en["home.lead.source.webform"])).toBeTruthy();
  expect(screen.queryByText(en["lead.spam"])).toBeNull();
});
