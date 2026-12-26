/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { homeDealsKey } from "../../lib/homedeals";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { homeDeals, leadRow, withLeads } from "../../testing/home.fixtures";
import { BriefScreen } from "./brief";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.localStorage.clear();
  window.location.hash = "";
});

const lead = (over: Parameters<typeof leadRow>[1] = {}) =>
  leadRow("l1", { name: "Pat Prospect", action: { kind: "call" }, ...over });

type Answer = Readonly<{
  status: "lead_closed" | "lead_opened" | "lead_open";
}>;

/** Home with one lead whose action is a call, and the answer the write gives. */
function stubLead({ status }: Answer) {
  let gone = false;
  const calls = stubApi({
    "GET /lead-disqualify-reasons": () =>
      jsonResponse({
        data: [
          {
            id: "r1",
            label: "No interest",
            label_key: null,
            sort_order: 10,
            active: true,
            system: true,
            lead_count: 0,
            version: 1,
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-01-01T00:00:00Z",
          },
        ],
      }),
    "GET /home/deals": () =>
      jsonResponse(withLeads(homeDeals(), gone ? [] : [lead()])),
    "POST /home/call-outcomes": () => {
      gone = status !== "lead_open";
      return jsonResponse({
        status: "recorded",
        item: { kind: "lead", id: "l1" },
        lead: {
          id: "l1",
          status:
            status === "lead_closed"
              ? "disqualified"
              : status === "lead_opened"
                ? "promoted"
                : "contacted",
        },
        opened:
          status === "lead_opened" ? { contact_id: "c9", deal_id: "d9" } : null,
        attempts: 0,
        propose_email: false,
        window_cannot_be_met: false,
        receipt: {
          call_id: "call-9",
          item: { kind: "lead", id: "l1" },
          outcome:
            status === "lead_opened" ? "meeting_booked" : "not_interested",
        },
      });
    },
  });
  return calls;
}

async function openPanel() {
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["home.workThrough"] }),
  );
  const panel = await screen.findByRole("region", {
    name: en["home.outcome.title"],
  });
  return { user, panel };
}

const posts = (calls: ReturnType<typeof stubApi>) =>
  calls.filter((call) => call.method === "POST");

it("offers the outcome panel on a lead whose action is a call, without Wrong contact", async () => {
  stubLead({ status: "lead_open" });
  render(<BriefScreen />);
  const { panel } = await openPanel();
  expect(
    within(panel).getByRole("button", { name: en["home.outcome.noAnswer"] }),
  ).toBeTruthy();
  expect(
    within(panel).queryByRole("button", {
      name: en["home.outcome.wrongContact"],
    }),
  ).toBeNull();
});

it("offers no panel on a lead whose action is an email", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        withLeads(homeDeals(), [lead({ action: { kind: "email" } })]),
      ),
  });
  render(<BriefScreen />);
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["home.workThrough"] }),
  );
  await screen.findByRole("heading", { level: 2, name: "Pat Prospect" });
  expect(
    screen.queryByRole("region", { name: en["home.outcome.title"] }),
  ).toBeNull();
});

it("closes the lead on Not interested, takes it off Home and keeps the receipt", async () => {
  const calls = stubLead({ status: "lead_closed" });
  render(<BriefScreen />);
  const { user, panel } = await openPanel();
  await user.click(
    within(panel).getByRole("button", { name: en["home.outcome.reached"] }),
  );
  await user.click(
    screen.getByRole("button", { name: en["home.outcome.notInterested"] }),
  );
  await user.click(
    screen.getByRole("button", { name: en["home.outcome.record"] }),
  );
  expect(
    await screen.findByText(en["home.outcome.needLeadReason"]),
  ).toBeTruthy();
  expect(posts(calls)).toHaveLength(0);
  await user.click(screen.getByLabelText(`${en["lead.disqualify.reason"]} *`));
  await user.click(await screen.findByRole("option", { name: "No interest" }));
  await user.type(
    screen.getByLabelText(en["lead.disqualify.note"]),
    "No budget",
  );
  await user.click(
    screen.getByRole("button", { name: en["home.outcome.record"] }),
  );
  await waitFor(() => expect(posts(calls)).toHaveLength(1));
  expect(posts(calls)[0]?.body).toMatchObject({
    item: { kind: "lead", id: "l1" },
    outcome: "not_interested",
    reason_id: "r1",
    text: "No budget",
  });
  expect(posts(calls)[0]?.body).not.toHaveProperty("confirmed");
  const log = await screen.findByRole("region", {
    name: en["home.outcome.logged"],
  });
  expect(within(log).getByText(/Not interested: Pat Prospect/)).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: en["home.workThrough"] }),
  ).toBeNull();
});

it("turns the lead into a contact with a deal on Meeting booked, with no Undo", async () => {
  const calls = stubLead({ status: "lead_opened" });
  render(<BriefScreen />);
  const { user, panel } = await openPanel();
  await user.click(
    within(panel).getByRole("button", { name: en["home.outcome.reached"] }),
  );
  await user.click(
    screen.getByRole("button", { name: en["home.outcome.meetingBooked"] }),
  );
  const choice = screen.getByRole("checkbox", {
    name: en["home.outcome.openDeal"],
  });
  expect((choice as HTMLInputElement).checked).toBe(true);
  await user.type(screen.getByLabelText(en["home.outcome.time"]), "23:55");
  await user.click(
    screen.getByRole("button", { name: en["home.outcome.record"] }),
  );
  await waitFor(() => expect(posts(calls)).toHaveLength(1));
  expect(posts(calls)[0]?.body).toMatchObject({
    item: { kind: "lead", id: "l1" },
    outcome: "meeting_booked",
    open_deal: true,
  });
  const log = await screen.findByRole("region", {
    name: en["home.outcome.logged"],
  });
  expect(
    within(log).getByRole("link", { name: en["home.outcome.openedDeal"] }),
  ).toBeTruthy();
  expect(within(log).queryByRole("button", { name: /^Undo/ })).toBeNull();
});

it("keeps an open call when a reply moves its lead to waiting and closes it on removal", async () => {
  let day = withLeads(homeDeals(), [lead()]);
  stubApi({ "GET /home/deals": () => jsonResponse(day) });
  const { client } = render(<BriefScreen />);
  const { panel, user } = await openPanel();
  await user.click(
    within(panel).getByRole("button", { name: en["home.outcome.reached"] }),
  );
  day = withLeads(homeDeals(), []);
  day.leads.waiting = [
    { id: "l1", name: "Pat Prospect", replied_at: day.as_of },
  ];
  await act(() => client.invalidateQueries({ queryKey: homeDealsKey }));
  expect(
    await screen.findByRole("button", { name: en["home.outcome.followUp"] }),
  ).toBeTruthy();
  day = homeDeals();
  await act(() => client.invalidateQueries({ queryKey: homeDealsKey }));
  await waitFor(() =>
    expect(
      screen.queryByRole("region", { name: en["home.outcome.title"] }),
    ).toBeNull(),
  );
});
