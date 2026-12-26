/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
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

function show(writes: boolean, row = lead) {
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
      data={withLeads(homeDeals(), [row])}
      read={{ pending: false, refreshFailed: false, onRetry: () => {} }}
    />,
  );
  return closed;
}

const nameButton = () => screen.getByRole("button", { name: "Jonas Petersen" });

function card() {
  const shell = nameButton().closest<HTMLElement>(".daily-lead-card");
  if (!shell) throw new Error("the card is not drawn");
  return shell;
}

it("names the lead on Spam, beside the lead's own button and never inside it", async () => {
  const closed = show(true);
  const spam = await screen.findByRole("button", {
    name: "Mark Jonas Petersen as spam",
  });
  expect(nameButton().contains(spam)).toBe(false);
  expect(card().contains(spam)).toBe(true);
  await userEvent.setup().click(spam);
  await waitFor(() => expect(closed).toHaveBeenCalledOnce());
  expect(window.location.hash).toBe("");
});

it("opens the lead from its name and from the verb under it", async () => {
  show(true);
  const user = userEvent.setup();
  await user.click(nameButton());
  expect(window.location.hash).toContain(lead.id);
  window.location.hash = "";
  await user.click(
    within(card()).getByRole("button", {
      name: `${en["daily.priority.inquiry"]}: Jonas Petersen`,
    }),
  );
  expect(window.location.hash).toContain(lead.id);
});

it("keeps the source in the score's reason and the way in on a card without Spam", async () => {
  show(false);
  const score = card().querySelector<HTMLElement>(".readonly-value");
  if (!score) throw new Error("the score is not drawn");
  act(() => score.focus());
  expect((await screen.findByRole("tooltip")).textContent).toContain(
    en["home.lead.source.webform"],
  );
  expect(screen.queryByText(en["lead.spam"])).toBeNull();
});

it("prints the source of a lead whose score is hidden", () => {
  show(false, { ...lead, score_hidden: true });
  expect(card().querySelector(".readonly-value")).toBeNull();
  expect(within(card()).getByText(en["home.lead.source.webform"])).toBeTruthy();
});
